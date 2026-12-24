package main

import "testing"

func TestHomeModelIsSeparateOnlyWhenConfigured(t *testing.T) {
	base := `"mode":"hybrid","llm_base_url":"http://127.0.0.1:1/v1","llm_model":"large"`
	for _, tc := range []struct{ body, want string }{
		{`{` + base + `}`, "large"},
		{`{` + base + `,"home_llm_model":"fast"}`, "fast"},
	} {
		cfg, err := readConfig(configFile(t, tc.body))
		if err != nil {
			t.Fatal(err)
		}
		lc := newLLMClient(cfg, "key")
		home := newHomeLLMClient(cfg, "key", lc)
		if lc.Model != "large" || home.Model != tc.want || home.BaseURL != lc.BaseURL || home.APIKey != "key" {
			t.Errorf("%s: main=%q home=%q", tc.body, lc.Model, home.Model)
		}
		if (home == lc) != (tc.want == "large") {
			t.Errorf("%s: unexpected client sharing", tc.body)
		}
	}
}
