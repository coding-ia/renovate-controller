package controller

import (
	"context"
	"fmt"
	"strings"

	"github.com/coding-ia/renovate-controller/internal/processor"
	"github.com/coding-ia/renovate-controller/internal/secrets"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Run renovate",
	Long:  `Run renovate tasks in ECS cluster`,
	RunE:  runCommand,
}

func runCommand(cmd *cobra.Command, args []string) error {
	appId := viper.GetString("appId")
	pemSecretArn := viper.GetString("pem-aws-secret")
	githubEndpoint := viper.GetString("endpoint")
	containerName := viper.GetString("container-name")
	subnets := viper.GetString("subnet-ids")
	securityGroups := viper.GetString("security-group-ids")
	publicIP := viper.GetBool("assign-public-ip")

	ctx := cmd.Context()
	privateKey, err := parsePrivateKey(ctx, pemSecretArn)
	if err != nil {
		return fmt.Errorf("error retrieving private key: %w", err)
	}

	task := viper.GetString("task")
	clusterName := viper.GetString("cluster")

	var subnetsSlice []string
	var securityGroupsSlice []string

	if subnets != "" {
		subnetsSlice = strings.Split(subnets, ",")
	}
	if securityGroups != "" {
		securityGroupsSlice = strings.Split(securityGroups, ",")
	}

	runConfig := &processor.RunCommandOptions{
		TaskDefinition: task,
		ClusterName:    clusterName,
		ContainerName:  containerName,
		AssignPublicIP: publicIP,
		Subnets:        subnetsSlice,
		SecurityGroups: securityGroupsSlice,
		TaskOptions: processor.TaskCommandOptions{
			ApplicationID: appId,
			PEMAWSSecret:  pemSecretArn,
			Endpoint:      githubEndpoint,
		},
	}

	githubConfig := &processor.GitHubConfig{
		ApplicationID: appId,
		PrivateKey:    privateKey,
		Endpoint:      githubEndpoint,
	}

	return processor.Run(ctx, githubConfig, runConfig)
}

func parsePrivateKey(ctx context.Context, pemSecretArn string) ([]byte, error) {
	secret, err := secrets.GetSecret(ctx, pemSecretArn)
	if err != nil {
		return nil, err
	}
	return []byte(secret), nil
}
