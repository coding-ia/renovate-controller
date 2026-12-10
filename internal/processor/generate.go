package processor

import (
	"context"
	"fmt"
	"log"
	"os"
	"text/template"

	"github.com/coding-ia/renovate-controller/internal/service"
	"github.com/coding-ia/renovate-controller/internal/store"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/go-github/v69/github"
)

type GenerateTaskFunc interface {
	GenerateConfig(ctx context.Context, organization string, repos []string, installationToken string, endpoint string) error
}

type GenerateTask interface {
	GenerateConfig(ctx context.Context) error
}

type GenerateCommand struct {
	CommandOptions GenerateCommandOptions
	GitHubClient   *github.Client
}

type GenerateCommandOptions struct {
	InstallationID int64
	S3Bucket       string
	S3ConfigKey    string
	Output         string
}

type GenerateFuncCallback struct {
	Command GenerateCommand
}

func (g GenerateCommand) GenerateConfig(ctx context.Context) error {
	var generateTask GenerateTaskFunc
	generateTask = &GenerateFuncCallback{
		Command: g,
	}

	svc := service.NewRenovateGitHubApplicationService(g.GitHubClient)
	err := svc.ProcessInstallationRepository(ctx, g.CommandOptions.InstallationID, generateTask.GenerateConfig)
	if err != nil {
		return fmt.Errorf("error while processing repositories: %w", err)
	}

	return nil
}

func Generate(ctx context.Context, githubConfig *GitHubConfig, options GenerateCommandOptions) error {
	parsedKey, err := jwt.ParseRSAPrivateKeyFromPEM(githubConfig.PrivateKey)
	if err != nil {
		return err
	}

	tokenString, err := service.GenerateJWT(githubConfig.ApplicationID, parsedKey)
	if err != nil {
		return fmt.Errorf("error generating JWT: %w", err)
	}

	client, err := service.CreateClient(ctx, tokenString, githubConfig.Endpoint)
	if err != nil {
		return fmt.Errorf("error creating github client: %w", err)
	}

	var renovateTask GenerateTask
	renovateTask = &GenerateCommand{
		CommandOptions: options,
		GitHubClient:   client,
	}

	err = renovateTask.GenerateConfig(ctx)
	if err != nil {
		return fmt.Errorf("error creating renovate tasks: %w", err)
	}

	return nil
}

type TemplateData struct {
	InstallationToken string
	Endpoint          string
	Organization      string
	Repositories      []string
}

func (g GenerateFuncCallback) GenerateConfig(ctx context.Context, organization string, repos []string, installationToken string, endpoint string) error {
	config, err := store.GetS3Object(ctx, g.Command.CommandOptions.S3Bucket, g.Command.CommandOptions.S3ConfigKey)
	if err != nil {
		return fmt.Errorf("error retrieving S3 configuration template: %w", err)
	}

	tmpl, err := template.New("config").Parse(config)
	if err != nil {
		return fmt.Errorf("failed to parse template: %w", err)
	}

	data := TemplateData{
		InstallationToken: installationToken,
		Endpoint:          endpoint,
		Organization:      organization,
		Repositories:      repos,
	}

	log.Printf("Template 'Endpoint' = '%s'", data.Endpoint)

	file, err := os.Create(g.Command.CommandOptions.Output)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	defer file.Close()

	err = tmpl.Execute(file, data)
	if err != nil {
		return fmt.Errorf("failed to execute template: %w", err)
	}

	log.Printf("Template successfully created at '%s'", g.Command.CommandOptions.Output)
	return nil
}
