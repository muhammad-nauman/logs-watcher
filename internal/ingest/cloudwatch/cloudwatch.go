package cloudwatch

import (
	"context"
	"errors"
	"fmt"
	"time"

	"logs-watcher/internal/config"
	"logs-watcher/internal/ingest"
	"logs-watcher/internal/state"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

type Source struct {
	Cfg   config.CloudWatchConfig
	Store *state.Store
}

func (s Source) Name() string { return "cloudwatch" }

func (s Source) Fetch(window time.Duration, maxEvents int) ([]ingest.Event, error) {
	if len(s.Cfg.LogGroups) == 0 {
		return nil, errors.New("no cloudwatch log groups configured")
	}
	if maxEvents <= 0 {
		maxEvents = 10000
	}
	ctx := context.Background()
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(s.Cfg.Region))
	if err != nil {
		return nil, err
	}
	if s.Cfg.AssumeRoleARN != "" {
		stsClient := sts.NewFromConfig(awsCfg)
		provider := stscreds.NewAssumeRoleProvider(stsClient, s.Cfg.AssumeRoleARN)
		awsCfg.Credentials = aws.NewCredentialsCache(provider)
	}

	client := cloudwatchlogs.NewFromConfig(awsCfg)
	now := time.Now()
	start := now.Add(-window).UnixMilli()
	end := now.UnixMilli()

	var events []ingest.Event
	for _, group := range s.Cfg.LogGroups {
		if s.Store != nil {
			key := fmt.Sprintf("cloudwatch:%s", group)
			if v, ok := s.Store.Get(key); ok && v > 0 {
				start = maxInt64(start, v+1)
			}
		}
		input := &cloudwatchlogs.FilterLogEventsInput{
			LogGroupName:  aws.String(group),
			FilterPattern: aws.String(s.Cfg.FilterPattern),
			StartTime:     aws.Int64(start),
			EndTime:       aws.Int64(end),
			Limit:         aws.Int32(int32(maxEvents)),
		}
		p := cloudwatchlogs.NewFilterLogEventsPaginator(client, input)
		for p.HasMorePages() {
			page, err := p.NextPage(ctx)
			if err != nil {
				return nil, err
			}
			pageEvents := toEvents(group, page.Events)
			events = append(events, pageEvents...)
			if len(events) >= maxEvents {
				if s.Store != nil {
					key := fmt.Sprintf("cloudwatch:%s", group)
					s.Store.Set(key, end)
					_ = s.Store.Save()
				}
				return events[:maxEvents], nil
			}
		}
		if s.Store != nil {
			key := fmt.Sprintf("cloudwatch:%s", group)
			s.Store.Set(key, end)
			_ = s.Store.Save()
		}
	}
	return events, nil
}

func toEvents(group string, evs []types.FilteredLogEvent) []ingest.Event {
	out := make([]ingest.Event, 0, len(evs))
	for _, e := range evs {
		ts := time.Now()
		if e.Timestamp != nil {
			ts = time.UnixMilli(*e.Timestamp)
		}
		msg := ""
		if e.Message != nil {
			msg = *e.Message
		}
		out = append(out, ingest.Event{
			Timestamp: ts,
			Message:   msg,
			Raw:       msg,
			Source:    group,
			Tags: map[string]string{
				"log_stream": aws.ToString(e.LogStreamName),
			},
		})
	}
	return out
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
