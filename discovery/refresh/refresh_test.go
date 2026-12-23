// Copyright 2019 The Prometheus Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package refresh

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/model"

	"github.com/prometheus/prometheus/discovery/targetgroup"
	"github.com/prometheus/prometheus/util/testutil"
)

func TestRefresh(t *testing.T) {
	tg1 := []*targetgroup.Group{
		{
			Source: "tg",
			Targets: []model.LabelSet{
				{
					model.LabelName("t1"): model.LabelValue("v1"),
				},
				{
					model.LabelName("t2"): model.LabelValue("v2"),
				},
			},
			Labels: model.LabelSet{
				model.LabelName("l1"): model.LabelValue("lv1"),
			},
		},
	}
	tg2 := []*targetgroup.Group{
		{
			Source: "tg",
		},
	}

	var i int
	refresh := func(ctx context.Context) ([]*targetgroup.Group, error) {
		i++
		switch i {
		case 1:
			return tg1, nil
		case 2:
			return tg2, nil
		}
		return nil, fmt.Errorf("some error")
	}
	interval := time.Millisecond
	d := NewDiscovery(nil, "test", interval, refresh)

	ch := make(chan []*targetgroup.Group)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Run(ctx, ch)

	tg := <-ch
	testutil.Equals(t, tg1, tg)

	tg = <-ch
	testutil.Equals(t, tg2, tg)

	tick := time.NewTicker(2 * interval)
	defer tick.Stop()
	select {
	case <-ch:
		t.Fatal("Unexpected target group")
	case <-tick.C:
	}
}

func TestRefreshDuration(t *testing.T) {
	const sleep = 10 * time.Millisecond
	d := NewDiscovery(nil, "test_duration", time.Hour, func(context.Context) ([]*targetgroup.Group, error) {
		time.Sleep(sleep)
		return nil, nil
	})
	// The summary is shared across tests, so compare against its prior state.
	before := &dto.Metric{}
	testutil.Ok(t, d.duration.(prometheus.Metric).Write(before))
	_, err := d.refresh(context.Background())
	testutil.Ok(t, err)
	after := &dto.Metric{}
	testutil.Ok(t, d.duration.(prometheus.Metric).Write(after))

	testutil.Equals(t, before.GetSummary().GetSampleCount()+1, after.GetSummary().GetSampleCount())
	observed := after.GetSummary().GetSampleSum() - before.GetSummary().GetSampleSum()
	testutil.Assert(t, observed >= sleep.Seconds(), "refresh duration %vs does not cover the refresh", observed)
}
