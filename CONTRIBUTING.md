# Contributing

Thanks for helping improve the StatusDrift Terraform provider.

## Bugs and feature requests

Open an [issue](https://github.com/apptlysoft/terraform-provider-statusdrift/issues/new/choose). For a bug, include the provider version, the Terraform version, a minimal configuration and the full error output. Remove API keys and other secrets first.

Report security problems privately, as described in [SECURITY.md](SECURITY.md).

## Pull requests

Small fixes to code, documentation and examples are welcome. For anything larger, open an issue first so we can agree on the approach.

This repository is published from an internal one, release by release. An accepted pull request is applied there and ships with the next release, so it is closed with a reference to that release instead of being merged directly.

## Development

Requirements: Go (the version in `go.mod`) and Terraform 1.0 or later.

```bash
make build      # build the provider binary
make test       # run the unit tests
make generate   # regenerate the documentation in docs/
```

The files in `docs/` are generated from the schema descriptions and from `templates/` and `examples/`. Change those sources and run `make generate`; do not edit `docs/` by hand.

To try a local build, point Terraform at the directory that holds the binary with a `dev_overrides` block in your CLI configuration file:

```hcl
provider_installation {
  dev_overrides {
    "apptlysoft/statusdrift" = "/path/to/terraform-provider-statusdrift"
  }
  direct {}
}
```

## License

By contributing you agree that your contribution is licensed under the [Mozilla Public License 2.0](LICENSE).
