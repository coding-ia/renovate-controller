package controller

import (
	"fmt"

	"github.com/coding-ia/renovate-controller/internal/processor"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var generateConfigCmd = &cobra.Command{
	Use:   "generate-config",
	Short: "Genereate renovate config",
	Long:  ``,
	RunE:  generateConfigCommand,
}

func generateConfigCommand(cmd *cobra.Command, args []string) error {
	appId := viper.GetString("appId")
	pemSecretArn := viper.GetString("pem-aws-secret")
	githubEndpoint := viper.GetString("endpoint")
	installationId := viper.GetInt64("installationId")
	s3Bucket := viper.GetString("s3-bucket")
	s3ConfigKey := viper.GetString("s3-config-key")
	output := viper.GetString("output")

	ctx := cmd.Context()
	privateKey, err := parsePrivateKey(ctx, pemSecretArn)
	if err != nil {
		return fmt.Errorf("error retrieving private key: %w", err)
	}

	githubConfig := &processor.GitHubConfig{
		ApplicationID: appId,
		PrivateKey:    privateKey,
		Endpoint:      githubEndpoint,
	}

	options := processor.GenerateCommandOptions{
		InstallationID: installationId,
		Output:         output,
		S3Bucket:       s3Bucket,
		S3ConfigKey:    s3ConfigKey,
	}

	return processor.Generate(ctx, githubConfig, options)
}
