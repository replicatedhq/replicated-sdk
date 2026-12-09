package helm

import (
	"os"

	"github.com/pkg/errors"
	"helm.sh/helm/v4/pkg/action"
	releasev1 "helm.sh/helm/v4/pkg/release/v1"
	"helm.sh/helm/v4/pkg/storage/driver"
)

func IsHelmManaged() bool {
	return os.Getenv("IS_HELM_MANAGED") == "true"
}

func GetReleaseName() string {
	return os.Getenv("HELM_RELEASE_NAME")
}

func GetReleaseNamespace() string {
	return os.Getenv("HELM_RELEASE_NAMESPACE")
}

func GetParentChartURL() string {
	return os.Getenv("HELM_PARENT_CHART_URL")
}

func GetHelmDriver() string {
	return os.Getenv("HELM_DRIVER")
}

// toV1Release converts the release.Releaser interface returned by helm v4
// actions back into the concrete release type. All storage drivers decode
// stored releases into *releasev1.Release, so any other type is unexpected
// and surfaced as an error rather than silently dropped.
func toV1Release(r any) (*releasev1.Release, error) {
	if r == nil {
		return nil, nil
	}
	if rel, ok := r.(*releasev1.Release); ok {
		return rel, nil
	}
	return nil, errors.Errorf("unexpected helm release type %T", r)
}

func GetReleaseHistory() ([]*releasev1.Release, error) {
	client := action.NewHistory(cfg)
	releases, err := client.Run(GetReleaseName())
	if err != nil {
		if errors.Cause(err) == driver.ErrReleaseNotFound {
			return nil, nil
		}
		return nil, errors.Wrap(err, "failed to list releases")
	}

	history := make([]*releasev1.Release, 0, len(releases))
	for _, r := range releases {
		rel, err := toV1Release(r)
		if err != nil {
			return nil, err
		}
		history = append(history, rel)
	}

	return history, nil
}

func GetRelease(releaseName string) (*releasev1.Release, error) {
	client := action.NewGet(cfg)
	release, err := client.Run(releaseName)
	if err != nil {
		if errors.Cause(err) == driver.ErrReleaseNotFound {
			return nil, nil
		}
		return nil, errors.Wrap(err, "failed to get release")
	}

	return toV1Release(release)
}
