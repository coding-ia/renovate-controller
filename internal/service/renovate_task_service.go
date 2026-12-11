package service

import (
	"context"
	"fmt"
	"log"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

type ECSVPCConfig struct {
	Subnets        []string
	AssignPublicIP bool
	SecurityGroups []string
}

type ECSConfig struct {
	Cluster      string
	Task         string
	Container    string
	AWSVPCConfig ECSVPCConfig
}

type TaskService struct {
	Config ECSConfig

	ecsClient *ecs.Client
	ec2Client *ec2.Client
}

type RenovateTaskService interface {
	RunTask(ctx context.Context, runConfig RunTaskConfig) (*ecs.RunTaskOutput, error)
}

func NewRenovateTaskService(ctx context.Context, ecsConfig ECSConfig) (*TaskService, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf(
			"failed to load AWS configuration: %w", err,
		)
	}

	return &TaskService{
		Config:    ecsConfig,
		ecsClient: ecs.NewFromConfig(cfg),
		ec2Client: ec2.NewFromConfig(cfg),
	}, nil
}

type RunTaskConfig struct {
	ApplicationID  string
	InstallationID string
}

func (t *TaskService) RunTask(ctx context.Context, runConfig RunTaskConfig) (*ecs.RunTaskOutput, error) {
	var subnets []string
	var securityGroups []string
	var err error

	if len(t.Config.AWSVPCConfig.Subnets) == 0 {
		subnets, err = filterSubnets(ctx, t.ec2Client)
		if err != nil {
			return nil, err
		}
	} else {
		subnets = t.Config.AWSVPCConfig.Subnets
	}

	if len(subnets) == 0 {
		return nil, fmt.Errorf("no subnets found")
	}

	if len(t.Config.AWSVPCConfig.SecurityGroups) == 0 {
		securityGroups, err = filterSecurityGroups(ctx, t.ec2Client)
		if err != nil {
			return nil, err
		}
	} else {
		securityGroups = t.Config.AWSVPCConfig.SecurityGroups
	}

	assignPublicIP := types.AssignPublicIpDisabled
	if t.Config.AWSVPCConfig.AssignPublicIP {
		assignPublicIP = types.AssignPublicIpEnabled
	} else {
		if len(securityGroups) == 0 {
			log.Printf("No security groups found and public IP disabled.")
		}
	}

	if len(securityGroups) == 0 {
		log.Printf("No security groups found; using default VPC security group")
	}

	runTaskInput := &ecs.RunTaskInput{
		Cluster:        aws.String(t.Config.Cluster),
		TaskDefinition: aws.String(t.Config.Task),
		LaunchType:     types.LaunchTypeFargate,
		NetworkConfiguration: &types.NetworkConfiguration{
			AwsvpcConfiguration: &types.AwsVpcConfiguration{
				AssignPublicIp: assignPublicIP,
				Subnets:        subnets,
				SecurityGroups: securityGroups,
			},
		},
		Overrides: &types.TaskOverride{
			ContainerOverrides: []types.ContainerOverride{
				{
					Name: aws.String("init"),
					Environment: []types.KeyValuePair{
						{
							Name:  aws.String("GITHUB_INSTALLATION_ID"),
							Value: aws.String(runConfig.InstallationID),
						},
					},
				},
			},
		},
	}

	runTaskOutput, err := t.ecsClient.RunTask(ctx, runTaskInput)
	if err != nil {
		return nil, err
	}

	if len(runTaskOutput.Failures) > 0 {
		return nil, fmt.Errorf(
			"ECS task failures: %+v",
			runTaskOutput.Failures,
		)
	}

	if len(runTaskOutput.Tasks) == 0 {
		return nil, fmt.Errorf("no task found")
	}

	return runTaskOutput, nil
}

func filterSubnets(ctx context.Context, ec2Client *ec2.Client) ([]string, error) {
	describeSubnetsInput := &ec2.DescribeSubnetsInput{
		Filters: []ec2types.Filter{
			{
				Name:   aws.String("tag:allow-renovate"),
				Values: []string{"true"},
			},
		},
	}

	result, err := ec2Client.DescribeSubnets(ctx, describeSubnetsInput)
	if err != nil {
		return nil, err
	}

	var subnetIDs []string
	for _, subnet := range result.Subnets {
		subnetIDs = append(subnetIDs, *subnet.SubnetId)
	}

	return subnetIDs, nil
}

func filterSecurityGroups(ctx context.Context, ec2Client *ec2.Client) ([]string, error) {
	filters := []ec2types.Filter{
		{
			Name:   aws.String("tag:renovate"),
			Values: []string{"true"},
		},
	}

	result, err := ec2Client.DescribeSecurityGroups(ctx, &ec2.DescribeSecurityGroupsInput{
		Filters: filters,
	})
	if err != nil {
		return nil, err
	}

	var securityGroupIDs []string
	for _, sg := range result.SecurityGroups {
		securityGroupIDs = append(securityGroupIDs, *sg.GroupId)
	}

	return securityGroupIDs, nil
}
