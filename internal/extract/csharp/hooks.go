package csharp

import (
	"regexp"
	"strings"

	"github.com/gaurangomkar/sremap/internal/extract/syntax"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

var hooks = []func(*syntax.File){awsClients}

var awsRe = regexp.MustCompile(`^Amazon([A-Z][A-Za-z0-9]*)Client$`)

// awsClients reports new AmazonS3Client() and friends from the AWS SDK.
func awsClients(f *syntax.File) {
	if !f.HasImport("Amazon") {
		return
	}
	for _, c := range f.Calls {
		name := c.Callee[strings.LastIndex(c.Callee, ".")+1:]
		if !c.New {
			// services.AddAWSService<IAmazonS3>()
			if c.Method == "AddAWSService" && c.Node != nil {
				if m := regexp.MustCompile(`IAmazon([A-Za-z0-9]+)`).FindStringSubmatch(c.Node.Text(f.Src)); m != nil {
					f.Fact(inventory.KindDependency, "aws", "AWS SDK: "+strings.ToLower(m[1]), c.Callee, c.Line, inventory.Declared, map[string]string{"call": c.Callee})
				}
			}
			continue
		}
		if m := awsRe.FindStringSubmatch(name); m != nil {
			f.Fact(inventory.KindDependency, "aws", "AWS SDK: "+strings.ToLower(m[1]), c.Callee, c.Line, inventory.Declared, map[string]string{"call": c.Callee})
		}
	}
}
