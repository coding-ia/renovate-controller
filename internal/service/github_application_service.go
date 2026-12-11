package service

import (
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"log"
	"net/url"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/go-github/v69/github"
	"golang.org/x/oauth2"
)

type enumerateFunc func(context.Context, *github.Installation) error
type processFunc func(context.Context, string, []string, string, string) error

type RenovateGitHubApplicationService interface {
	EnumerateInstallationRepositories(ctx context.Context, processor enumerateFunc) error
	ProcessInstallationRepository(ctx context.Context, installationId int64, processor processFunc) error
}

type ApplicationService struct {
	ApplicationID string
	Client        *github.Client
}

func NewRenovateGitHubApplicationService(client *github.Client) *ApplicationService {
	return &ApplicationService{
		Client: client,
	}
}

func (a *ApplicationService) EnumerateInstallationRepositories(ctx context.Context, processor enumerateFunc) error {
	var taskErrors error

	opts := &github.ListOptions{PerPage: 100}
	for {
		installations, resp, err := a.Client.Apps.ListInstallations(ctx, opts)
		if err != nil {
			return errors.Join(
				taskErrors,
				fmt.Errorf("error listing installations: %w", err),
			)
		}

		for _, installation := range installations {
			log.Printf("Processing installation %d", installation.GetID())

			if err := processor(ctx, installation); err != nil {
				taskErrors = errors.Join(
					taskErrors,
					fmt.Errorf("installation %d: %w", installation.GetID(), err),
				)
			}
		}

		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}

	return taskErrors
}

func (a *ApplicationService) ProcessInstallationRepository(ctx context.Context, installationId int64, processor processFunc) error {
	installation, _, err := a.Client.Apps.GetInstallation(ctx, installationId)
	if err != nil {
		return err
	}

	token, _, err := a.Client.Apps.CreateInstallationToken(ctx, installation.GetID(), nil)
	if err != nil {
		return err
	}

	installationToken := token.GetToken()
	installationClient, err := CreateClient(ctx, installationToken, a.Client.BaseURL.Host)
	if err != nil {
		return fmt.Errorf("error creating installation client: %w", err)
	}

	var repoList []string
	repoOpts := &github.ListOptions{PerPage: 100}
	for {
		repos, repoResp, err := installationClient.Apps.ListRepos(ctx, repoOpts)
		if err != nil {
			return err
		}

		for _, repo := range repos.Repositories {
			repoList = append(repoList, repo.GetFullName())
		}

		if repoResp.NextPage == 0 {
			break
		}
		repoOpts.Page = repoResp.NextPage
	}

	endpoint := fmt.Sprintf("%s://%s%s", a.Client.BaseURL.Scheme, a.Client.BaseURL.Host, a.Client.BaseURL.Path)
	return processor(ctx, installation.GetAccount().GetLogin(), repoList, installationToken, endpoint)
}

func CreateClient(ctx context.Context, token string, endpoint string) (*github.Client, error) {
	ts := oauth2.StaticTokenSource(
		&oauth2.Token{AccessToken: token},
	)
	tc := oauth2.NewClient(ctx, ts)

	var client *github.Client
	if endpoint == "" || endpoint == "api.github.com" {
		client = github.NewClient(tc)
	} else {
		endpointUrl, err := url.Parse(fmt.Sprintf("https://%s/api/v3/", endpoint))
		if err != nil {
			return nil, err
		}

		client = github.NewClient(tc)
		client.BaseURL = endpointUrl
		client.UploadURL = endpointUrl
	}

	return client, nil
}

func GenerateJWT(applicationID string, privateKey *rsa.PrivateKey) (string, error) {
	// Create the claims
	claims := jwt.MapClaims{
		"iat": time.Now().Add(time.Second * -60).Unix(), // Issued at time
		"exp": time.Now().Add(time.Minute * 5).Unix(),   // Expiration time (5 minutes from now)
		"iss": applicationID,                            // GitHub App ID
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)

	tokenString, err := token.SignedString(privateKey)
	if err != nil {
		return "", err
	}

	return tokenString, nil
}
