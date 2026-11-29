# dotnet-shipping

A small ASP.NET Core shipping service used to test the C# and appsettings
extractors. It is not meant to build as is.

`sremap-out/` holds what `sremap scan examples/dotnet-shipping` produces.
`go test ./cmd/sremap -run TestExamples` checks it, and `-update` rewrites it.

Things it does on purpose:

- `RatesClient.cs` talks to the rates service over plaintext gRPC.
- `LabelPrinter.cs` turns off TLS certificate checks for the label printer.
- The carrier HTTP client has a timeout and a Polly retry; the label printer
  client has neither.
- Connection strings live in `appsettings.json`. sremap shows only the host.
