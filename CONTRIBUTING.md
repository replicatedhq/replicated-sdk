## Development

Build and push the Replicated SDK image, SDK Helm chart, and wrapped test chart to GHCR:

```shell
make build-ghcr
```

The local destinations stay the same between runs: `ghcr.io/[USER]/replicated-sdk:dev`,
`oci://ghcr.io/[USER]/replicated:0.0.0`, and `oci://ghcr.io/[USER]/test-chart:0.1.0`.
`[USER]` is your GitHub username and defaults to your local username; override it with `LOCAL_USER` when running Make. Authenticate to GHCR with both `docker login ghcr.io` and `helm registry login ghcr.io` before publishing.
Each build overwrites these development artifacts. The SDK chart is also written to
`chart/replicated-0.0.0.tgz`, and build files are kept in `bin/sdk-image`.

Melange, APKO, Helm, jq, and their build prerequisites must already be installed.
The package build runs Melange with `sudo`.

You can then install the Helm chart using one of the following options:

**Option 1 (Integration mode)**:
This is the quickest way to get replicated up and running out of the box.

Notes:
- When replicated runs in integration mode, it returns mocked data instead of real data except for `/license` endpoints.
- Only a `Development` license ID is required to run replicated in integration mode.
- Integration mode is enabled by default when using a `Development` license.
- Integration mode is only supported for `Development` licenses.
- When using a license ID from a staging/okteto environment, the `replicatedAppEndpoint` field must be set accordingly. For example: `--set replicatedAppEndpoint=https://staging.replicated.app`.

To install replicated in integration mode, run the following command:
```bash
helm install replicated oci://ghcr.io/[USER]/replicated --version 0.0.0 --set integration.licenseID=[DEV_LICENSE_ID]
```

**Option 2 (Production mode)**:

Use the following command to install replicated in production mode:

**Note**: if using a `Development` license, disable integration mode by passing `--set integration.enabled=false` as well.

```shell
helm install replicated oci://ghcr.io/[USER]/replicated --version 0.0.0 \
    --namespace [NAMESPACE] \
    --set-file license=[path/to/license.yaml] \
    --set-file licenseFields=[path/to/license-fields.yaml] \
    --set appName=[APP_NAME] \
    --set channelID=[CHANNEL_ID] \
    --set channelName=[CHANNEL_NAME] \
    --set channelSequence=[CHANNEL_SEQUENCE] \
    --set releaseSequence=[RELEASE_SEQUENCE] \
    --set releaseCreatedAt=[VERSION_LABEL] \
    --set releaseNotes=[RELEASE_NOTES] \
    --set versionLabel=[VERSION_LABEL] \
    --set parentChartURL=[PARENT_CHART_URL] \
    --set replicatedAppEndpoint=[REPLICATED_APP_ENDPOINT] \
    --set statusInformers=[STATUS_INFORMERS]
```

Example:
```shell
helm install replicated oci://ghcr.io/[USER]/replicated --version 0.0.0 \
    --namespace default \
    --set-file license=license.yaml \
    --set-file licenseFields=license-fields.yaml \
    --set appName="My App" \
    --set channelID=1YGSYsmJEjIj2XlyK1vqjCwuyb1 \
    --set channelName=Beta \
    --set channelSequence=1 \
    --set releaseSequence=1 \
    --set releaseCreatedAt="2023-05-09T16:41:35.000Z" \
    --set releaseNotes="my release notes" \
    --set versionLabel="v1.0.0" \
    --set parentChartURL="oci://registry.replicated.com/my-app/my-channel/my-parent-chart" \
    --set replicatedAppEndpoint="https://enterprise.slackernews.app" \
    --set statusInformers="{default/deployment/nginx,default/statefulset/rqlite}"
```

**Note**: you can set the above values in the `values.yaml` file instead of using the `--set` flag for each field.

## Testing

Tests are automatically run in GitHub Actions after opening or updating a pull request.

Unit and Pact tests can be run locally using the `make test` command.

Pact tests live in the `pact/` directory at the root of the repository. pact-go v2 runs its mock server in-process through its FFI library, so running the tests requires only a C toolchain and the `libpact_ffi` shared library; the Ruby standalone CLI from https://github.com/pact-foundation/pact-ruby-standalone is no longer needed. Install the FFI library matching the pinned pact-go version with:

```
go run github.com/pact-foundation/pact-go/v2 install
```

or download a `libpact_ffi` release from https://github.com/pact-foundation/pact-reference and place it on your library search path. The Ruby standalone CLI is still required for the `publish-pact`, `can-i-deploy`, and `record-release` make targets, which use `pact-broker`.

## Release process
1. Compare the commits between the previous tag and the current commit on the main branch.
2. Share the details of the commit differences by posting a note on the Slack channels [#production-system](https://replicated.slack.com/archives/C0HFCF4JE) and [#wg-builders-plan](https://replicated.slack.com/archives/C0522NKK988).
3. Generate a new tag for the commits and proceed to push the tag to the repository using the following commands:
eg:
```bash
  SDK_TAG="0.0.1-beta.1"
  git checkout main && git pull
  git tag $SDK_TAG
  git push -u origin $SDK_TAG
```
4. Ensure that the GitHub actions associated with the newly created tag are executed, and verify that the updated Helm charts are successfully published to both the staging and production replicated registry.
5. Make sure to update the [Replicated SDK Documentation](https://docs.replicated.com/vendor/replicated-sdk-overview) by replacing all instances of the Replicated SDK version with the latest tag.
