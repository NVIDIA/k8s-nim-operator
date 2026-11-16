# NIM Operator documentation

## Where to edit

| Docs version | Pages | Navigation |
| --- | --- | --- |
| Dev | `fern/pages/` | `fern/current.yml` |
| Numbered release | `fern/versions/v<version>/pages/` | `fern/versions/v<version>.yml` |

Preserve page slugs and anchor aliases to keep existing links working.
[`docs.yml`](docs.yml) lists the published versions and their profiles.

Use `${NIM_OPERATOR_VERSION}` for commands that should use the version selected
by the profile, such as `--version=${NIM_OPERATOR_VERSION}`. Use literal
versions in release notes and statements about a specific release. Keep profile
variable names distinct from shell variables in code blocks. To show a literal
profile placeholder, write `\$\{NAME\}`.

## Local development

Use Node.js 24. From the repository root, run the checks and start the preview
with the CLI version pinned in [`fern.config.json`](fern.config.json).

```sh
fern_version=$(node -p 'require("./fern/fern.config.json").version')
npx --yes --package "fern-api@$fern_version" fern check --warnings
npx --yes --package "fern-api@$fern_version" fern docs md check
npx --yes --package "fern-api@$fern_version" fern docs broken-links --strict
npx --yes --package "fern-api@$fern_version" fern docs dev
```

The local preview normally runs at `http://localhost:3000/nim-operator`.
Fetching the shared NVIDIA theme requires a Fern login with NVIDIA organization
access.

## Manifest inputs and example output

Include standalone YAML and example output with Fern's `Code` component. This
example uses a path relative to `fern/pages/`.

```mdx
<Code src="../../manifests/docs/current/input/nim/serving/standalone/basic/retriever-embedding.yaml" language="yaml" />
```

The sources under [`manifests/docs/current/`](../manifests/docs/current/) are
shared across docs versions. Edit YAML in `input/` and example output in
`output/`. Test YAML changes with the relevant Kubernetes or Helm workflow.
Review every version that includes a changed file, and keep excerpt ranges
such as `lines="5-20"` and any highlights aligned with the source.

## Review and publish

Follow the [contribution process](../CONTRIBUTING.md) and review the Fern preview
linked from the pull request. A maintainer may need to approve the commit for
testing before the preview runs. Merging to `main` publishes the version catalog,
including [Dev](https://docs.nvidia.com/nim-operator/dev/).

To prepare a pull request for a new release, run `make docs-release` from the
repository root. For example, `make docs-release DOCS_VERSION=3.2.0` copies the
Dev pages and navigation, registers the new default version, and updates the
Dev profile. Review the generated changes and check the new version in the PR
preview.
