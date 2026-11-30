package helm

import (
	"fmt"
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

func GetReleaseHistory() ([]*releasev1.Release, error) {
	client := action.NewHistory(cfg)
	releases, err := client.Run(GetReleaseName())
	if err != nil {
		if errors.Cause(err) == driver.ErrReleaseNotFound {
			return nil, nil
		}
		return nil, errors.Wrap(err, "failed to list releases")
	}

	// client.Run returns the release.Releaser interface. Helm's storage
	// drivers always decode into the concrete *releasev1.Release.
	v1Releases := make([]*releasev1.Release, 0, len(releases))
	for _, r := range releases {
		v1Release, ok := r.(*releasev1.Release)
		if !ok {
			return nil, fmt.Errorf("unexpected helm release type %T", r)
		}
		v1Releases = append(v1Releases, v1Release)
	}

	return v1Releases, nil
}

func GetRelease(releaseName string) (*releasev1.Release, error) {
	client := action.NewGet(cfg)
	rel, err := client.Run(releaseName)
	if err != nil {
		if errors.Cause(err) == driver.ErrReleaseNotFound {
			return nil, nil
		}
		return nil, errors.Wrap(err, "failed to get release")
	}
	if rel == nil {
		return nil, nil
	}

	// client.Run returns the release.Releaser interface. Helm's storage
	// drivers always decode into the concrete *releasev1.Release.
	v1Release, ok := rel.(*releasev1.Release)
	if !ok {
		return nil, fmt.Errorf("unexpected helm release type %T", rel)
	}

	return v1Release, nil
}
