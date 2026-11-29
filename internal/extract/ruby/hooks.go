package ruby

import (
	"regexp"
	"strings"

	"github.com/gaurangomkar/sremap/internal/extract/syntax"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

var hooks = []func(*syntax.File){awsClients, grpcInsecure, optparseNames}

var awsRe = regexp.MustCompile(`^Aws\.([A-Za-z0-9]+)\.Client$`)

// awsClients reports Aws::S3::Client.new and friends.
func awsClients(f *syntax.File) {
	for _, c := range f.Calls {
		if m := awsRe.FindStringSubmatch(c.Callee); m != nil && c.New {
			f.Fact(inventory.KindDependency, "aws", "AWS SDK: "+strings.ToLower(m[1]), c.Callee, c.Line, inventory.Declared, map[string]string{"call": c.Callee})
		}
	}
}

const insecureGRPC = "This gRPC channel has no TLS (:this_channel_is_insecure). Fine inside a mesh that adds mTLS, otherwise traffic is readable on the wire."

func grpcInsecure(f *syntax.File) {
	for _, c := range f.Calls {
		if !c.New || !strings.HasSuffix(c.Callee, ".Stub") {
			continue
		}
		for _, v := range c.Positional() {
			if v.Text == ":this_channel_is_insecure" {
				f.Gap("plaintext-grpc", inventory.Low, insecureGRPC, c.Line)
			}
		}
	}
}

var longRe = regexp.MustCompile(`^--(?:\[no-\])?([\w-]+)`)

// optparseNames: the generic flag rule has no name for opts.on, so read
// the long option and the help text here.
func optparseNames(f *syntax.File) {
	if !f.HasImport("optparse") && !f.HasImport("OptionParser") {
		return
	}
	for _, c := range f.Calls {
		if c.Method != "on" {
			continue
		}
		var name, help string
		for _, v := range c.Positional() {
			s, ok := f.String(v)
			if !ok {
				continue
			}
			if m := longRe.FindStringSubmatch(s); m != nil && name == "" {
				name = m[1]
			} else if !strings.HasPrefix(s, "-") && help == "" {
				help = s
			}
		}
		if name == "" {
			continue
		}
		attrs := map[string]string{"call": c.Callee}
		if help != "" {
			attrs["help"] = help
		}
		f.Fact(inventory.KindConfig, "flag", name, "OptionParser#on", c.Line, inventory.Declared, attrs)
	}
}
