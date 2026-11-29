package policy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	CloudRunAPI      = "https://run.googleapis.com/v2"
	MetadataTokenURL = "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token"
	CourierTimeout   = 10 * time.Second
)

// JobCourier는 Cloud Run 잡(Job, 예: projects/<project>/locations/<region>/jobs/kratos-courier)의 실행을 요청하고
// 접수까지만 기다린다. 토큰은 메타데이터 서버에서 받는다. Job이 비어 있으면 아무것도 하지 않는다.
// 토큰 받기와 실행 요청을 합쳐 10초 안에 끝나지 않으면 실패다.
type JobCourier struct {
	Job      string
	runAPI   string
	tokenURL string
	timeout  time.Duration
	client   *http.Client
}

// NewJobCourier는 Cloud Run API와 메타데이터 서버로 job의 실행을 요청하는 JobCourier다
func NewJobCourier(job string) *JobCourier {
	return &JobCourier{
		Job:      job,
		runAPI:   CloudRunAPI,
		tokenURL: MetadataTokenURL,
		timeout:  CourierTimeout,
		client: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
}

// Start는 잡 실행을 요청한다
func (c *JobCourier) Start(ctx context.Context) error {
	if c.Job == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.tokenURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Metadata-Flavor", "Google")
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err := c.do(req, &token); err != nil {
		return err
	}
	if token.AccessToken == "" {
		return errors.New("메타데이터 서버 응답에 access_token이 없음")
	}

	req, err = http.NewRequestWithContext(ctx, http.MethodPost, c.runAPI+"/"+c.Job+":run", strings.NewReader("{}"))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	return c.do(req, nil)
}

// do는 요청을 보내고 2xx가 아니면 실패로 본다. out이 있으면 응답 본문을 JSON으로 읽는다
func (c *JobCourier) do(req *http.Request, out any) error {
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s: %s", req.Method, req.URL, resp.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
