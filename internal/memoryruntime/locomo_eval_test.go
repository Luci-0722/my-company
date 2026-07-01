package memoryruntime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
	"nocode_go/internal/llm/openai"
	"nocode_go/internal/memory"
)

func TestParseLoCoMoDatasetBuildsMessagesAndQA(t *testing.T) {
	input := []byte(`[
		{
			"conversation": {
				"speaker_a": "Caroline",
				"speaker_b": "Melanie",
				"session_1_date_time": "2023-05-07",
				"session_1": [
					{"dia_id": "D1:1", "speaker": "Caroline", "text": "I went to the LGBTQ support group today."},
					{"dia_id": "D1:2", "speaker": "Melanie", "text": "That sounds important."}
				],
				"session_2_date_time": "2023-05-25",
				"session_2": [
					{"dia_id": "D2:1", "speaker": "Melanie", "text": "I ran a charity race last Sunday."}
				]
			},
			"qa": [
				{"question": "When did Caroline go to the LGBTQ support group?", "answer": "7 May 2023", "evidence": ["D1:1"], "category": 2}
			]
		}
	]`)
	dataset, err := parseLoCoMoDataset(input)
	if err != nil {
		t.Fatalf("parseLoCoMoDataset() error = %v", err)
	}
	if len(dataset.Samples) != 1 {
		t.Fatalf("samples = %d, want 1", len(dataset.Samples))
	}
	sample := dataset.Samples[0]
	if sample.ID == "" {
		t.Fatal("sample id should be filled when source data omits sample_id")
	}
	if len(sample.Messages) != 3 {
		t.Fatalf("messages = %d, want 3", len(sample.Messages))
	}
	if sample.Messages[0].ID != "D1:1" || !strings.Contains(sample.Messages[0].Text, "2023-05-07") {
		t.Fatalf("first message not normalized with dialog id/date: %#v", sample.Messages[0])
	}
	if sample.Messages[2].ID != "D2:1" || !strings.Contains(sample.Messages[2].Text, "last Sunday") {
		t.Fatalf("second session message order wrong: %#v", sample.Messages[2])
	}
	if len(sample.QA) != 1 || sample.QA[0].CategoryLabel != "temporal" {
		t.Fatalf("qa not normalized: %#v", sample.QA)
	}
	if sample.QA[0].Evidence[0] != "D1:1" {
		t.Fatalf("evidence = %#v, want D1:1", sample.QA[0].Evidence)
	}
}

func TestParseLoCoMoDatasetJoinsAnswerAlternatives(t *testing.T) {
	input := []byte(`[
		{
			"sample_id": "conv-alt",
			"conversation": {
				"speaker_a": "A",
				"speaker_b": "B",
				"session_1_date_time": "2023-05-07",
				"session_1": [
					{"dia_id": "D1:1", "speaker": "A", "text": "I moved from Sweden."}
				]
			},
			"qa": [
				{"question": "Where did A move from?", "answer": ["Sweden", "the country of Sweden"], "evidence": ["D1:1"], "category": 1}
			]
		}
	]`)
	dataset, err := parseLoCoMoDataset(input)
	if err != nil {
		t.Fatal(err)
	}
	got := dataset.Samples[0].QA[0].Answer
	if got != "Sweden；the country of Sweden" {
		t.Fatalf("answer alternatives = %q", got)
	}
}

func TestLoadLoCoMoDatasetWithMetadataRecordsSourceAndHash(t *testing.T) {
	path := filepath.Join(t.TempDir(), "locomo.json")
	data := []byte(`[
		{
			"sample_id": "conv-local",
			"conversation": {
				"speaker_a": "Caroline",
				"speaker_b": "Melanie",
				"session_1_date_time": "2023-05-07",
				"session_1": [
					{"dia_id": "D1:1", "speaker": "Caroline", "text": "I went to the support group."}
				]
			},
			"qa": [
				{"question": "Where did Caroline go?", "answer": "support group", "evidence": ["D1:1"], "category": 1}
			]
		}
	]`)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := loadLoCoMoDatasetWithMetadata(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if result.Source != path {
		t.Fatalf("Source = %q, want %q", result.Source, path)
	}
	if result.SHA256 != loCoMoDatasetSHA256(data) {
		t.Fatalf("SHA256 = %q, want %q", result.SHA256, loCoMoDatasetSHA256(data))
	}
	if len(result.Dataset.Samples) != 1 || result.Dataset.Samples[0].ID != "conv-local" {
		t.Fatalf("Dataset = %#v, want conv-local", result.Dataset)
	}
}

func TestRenderLoCoMoEvalReportIncludesCategoryBreakdown(t *testing.T) {
	report := renderLoCoMoEvalReport(loCoMoEvalSummary{
		RunID:               "locomo-test-run",
		GitCommit:           "abc1234",
		DatasetSource:       "testdata/locomo.json",
		DatasetSHA256:       "abc123",
		Model:               "deepseek-v4-flash",
		SampleIDs:           []string{"conv-44", "conv-48"},
		QuestionRegex:       "Walking Dead|pastries",
		SampleOffset:        3,
		SampleLimit:         1,
		QAOffset:            10,
		QALimit:             2,
		MessageLimit:        120,
		MinAccuracy:         95,
		MinCategoryAccuracy: 90,
		Results: []loCoMoEvalResult{
			{Question: loCoMoQA{CategoryLabel: "single-hop", Evidence: []string{"D1:1"}}, EvidenceText: "- D1:1：Calvin said fixing cars calms me down.", JudgeScore: 1, OrganizeDuration: 2 * time.Second, RecallDurationMS: 1200, JudgeDurationMS: 300},
			{Question: loCoMoQA{CategoryLabel: "temporal"}, JudgeScore: 0, JudgeReason: "missing date", OrganizeDuration: 4 * time.Second, RecallDurationMS: 1800, JudgeDurationMS: 500, Error: "recall timeout"},
		},
	})
	for _, want := range []string{
		"# LoCoMo 长期记忆评测报告",
		"- run_id：locomo-test-run",
		"- git_commit：abc1234",
		"- dataset_source：testdata/locomo.json",
		"- dataset_sha256：abc123",
		"- 模型：deepseek-v4-flash",
		"- sample_ids：conv-44, conv-48",
		"- question_regex：Walking Dead|pastries",
		"- sample_offset：3",
		"- qa_offset：10",
		"- message_limit：120",
		"- min_accuracy_percent：95",
		"- min_category_accuracy_percent：90",
		"- 总体准确率：1/2 50.00%",
		"- 运行错误：1",
		"- 平均 organize：3s",
		"- 平均 recall：1500ms",
		"- 平均 judge：400ms",
		"- 平均总耗时：4.9s",
		"- single-hop：1/1 100.00%",
		"- temporal：0/1 0.00%",
		"- 证据：D1:1",
		"证据原文：",
		"Calvin said fixing cars calms me down.",
		"missing date",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("report missing %q:\n%s", want, report)
		}
	}
}

func TestLoCoMoEvalErrorsCollectsRuntimeFailures(t *testing.T) {
	errors := loCoMoEvalErrors(loCoMoEvalSummary{Results: []loCoMoEvalResult{
		{SampleID: "conv-ok", Question: loCoMoQA{Question: "ok"}, JudgeScore: 1},
		{SampleID: "conv-fail", Question: loCoMoQA{Question: "What failed?"}, Error: "organize: status=402"},
		{SampleID: "conv-empty", Error: "recall: timeout"},
	}})
	if len(errors) != 2 {
		t.Fatalf("errors = %#v, want 2 runtime failures", errors)
	}
	for _, want := range []string{
		"conv-fail What failed?: organize: status=402",
		"conv-empty result-03: recall: timeout",
	} {
		if !strings.Contains(strings.Join(errors, "\n"), want) {
			t.Fatalf("errors missing %q: %#v", want, errors)
		}
	}
}

func TestLoCoMoEvalAccuracyFailureEnforcesMinimumPercent(t *testing.T) {
	summary := loCoMoEvalSummary{Results: []loCoMoEvalResult{
		{JudgeScore: 1},
		{JudgeScore: 1},
		{JudgeScore: 0},
		{JudgeScore: 0},
	}}
	if failure := loCoMoEvalAccuracyFailure(summary, 50); failure != "" {
		t.Fatalf("50%% threshold should pass, got %q", failure)
	}
	failure := loCoMoEvalAccuracyFailure(summary, 75)
	for _, want := range []string{"50.00%", "75.00%", "2/4"} {
		if !strings.Contains(failure, want) {
			t.Fatalf("failure missing %q: %s", want, failure)
		}
	}
	if failure := loCoMoEvalAccuracyFailure(loCoMoEvalSummary{}, 1); !strings.Contains(failure, "没有可计分结果") {
		t.Fatalf("empty summary should fail minimum accuracy: %q", failure)
	}
	if failure := loCoMoEvalAccuracyFailure(loCoMoEvalSummary{}, 0); !strings.Contains(failure, "没有可计分结果") {
		t.Fatalf("empty summary should fail even without minimum accuracy: %q", failure)
	}
}

func TestLoCoMoEvalCategoryAccuracyFailureEnforcesMinimumPercent(t *testing.T) {
	summary := loCoMoEvalSummary{Results: []loCoMoEvalResult{
		{Question: loCoMoQA{CategoryLabel: "single-hop"}, JudgeScore: 1},
		{Question: loCoMoQA{CategoryLabel: "single-hop"}, JudgeScore: 1},
		{Question: loCoMoQA{CategoryLabel: "temporal"}, JudgeScore: 1},
		{Question: loCoMoQA{CategoryLabel: "temporal"}, JudgeScore: 0},
	}}
	if failure := loCoMoEvalCategoryAccuracyFailure(summary, 50); failure != "" {
		t.Fatalf("50%% category threshold should pass, got %q", failure)
	}
	failure := loCoMoEvalCategoryAccuracyFailure(summary, 75)
	for _, want := range []string{"temporal", "50.00%", "75.00%", "1/2"} {
		if !strings.Contains(failure, want) {
			t.Fatalf("category failure missing %q: %s", want, failure)
		}
	}
	if failure := loCoMoEvalCategoryAccuracyFailure(summary, 0); failure != "" {
		t.Fatalf("0%% category threshold should be disabled, got %q", failure)
	}
}

func TestLoCoMoRecallContainsStandardAnswerAcceptsEquivalentDates(t *testing.T) {
	recall := "Melanie 在 2023 年 7 月 5 日（2023 年 7 月 6 日会话的昨天）去了博物馆。"
	if !loCoMoRecallContainsStandardAnswer("5 July 2023", recall) {
		t.Fatalf("expected equivalent Chinese date to match standard answer")
	}
}

func TestLoCoMoRecallContainsStandardAnswerRejectsMonthOnlyForSpecificDate(t *testing.T) {
	recall := "Calvin 在东京的演出是 2023 年 5 月。"
	if loCoMoRecallContainsStandardAnswer("last week of May 2023", recall) {
		t.Fatalf("month-only recall should not match a more specific week answer")
	}
}

func TestLoCoMoStandardQAMetricsUseExtractedAnswerSection(t *testing.T) {
	recall := strings.Join([]string{
		"## 回忆结果",
		"**The gold necklace with a diamond pendant.**",
		"This answer comes from the image caption.",
		"",
		"## 证据",
		"- [[raw:D4:24]] 图片描述：a photo of a gold necklace with a diamond pendant",
	}, "\n")
	prediction := loCoMoPredictionFromRecall(recall)
	if prediction != "The gold necklace with a diamond pendant." {
		t.Fatalf("prediction = %q", prediction)
	}
	if !loCoMoStandardExactMatch(prediction, "a gold necklace with a diamond pendant") {
		t.Fatalf("expected normalized exact match")
	}
	if got := loCoMoStandardF1("necklace", loCoMoQA{Answer: "a gold necklace with a diamond pendant", Category: 2}); got <= 0 || got >= 1 {
		t.Fatalf("partial f1 = %.4f, want between 0 and 1", got)
	}
	if got := loCoMoStandardF1("Norway", loCoMoQA{Answer: "Norway；Sweden", Category: 3}); got != 1 {
		t.Fatalf("category 3 first gold f1 = %.4f, want 1", got)
	}
}

func TestLoCoMoStandardF1UsesOfficialCategoryRules(t *testing.T) {
	if got := loCoMoStandardF1("dancing", loCoMoQA{Answer: "by dancing", Category: 4}); got <= 0 || got >= 1 {
		t.Fatalf("category 4 phrase f1 = %.4f, want partial score", got)
	}
	if got := loCoMoStandardF1("adopting", loCoMoQA{Answer: "adoption", Category: 2}); got != 1 {
		t.Fatalf("porter stem f1 = %.4f, want 1", got)
	}
	if got := loCoMoStandardF1("pottery, painting, swimming", loCoMoQA{Answer: "Pottery, painting, camping, museum, swimming, hiking", Category: 1}); got <= 0.45 || got >= 0.55 {
		t.Fatalf("category 1 multi-answer f1 = %.4f, want around 0.5", got)
	}
	if got := loCoMoStandardF1("I don't know", loCoMoQA{Answer: "unknown", Category: 5}); got != 1 {
		t.Fatalf("category 5 refusal f1 = %.4f, want 1", got)
	}
	if got := loCoMoStandardF1("some answer", loCoMoQA{Answer: "unknown", Category: 5}); got != 0 {
		t.Fatalf("category 5 non-refusal f1 = %.4f, want 0", got)
	}
}

func TestLoCoMoStandardQARecallQueryRequiresEnglishShortAnswer(t *testing.T) {
	query := loCoMoStandardQARecallQuery("When did Melanie go to the museum?")
	for _, want := range []string{
		"When did Melanie go to the museum?",
		"LoCoMo-QA answer prediction protocol",
		"final answer in English",
		"shortest sufficient span",
		"Answer only the slot asked",
		"For yes/no questions",
		"For \"when\" questions",
		"subject binding exact",
		"answer span clean",
		"Prefer exact words from memory evidence",
		"direct raw evidence",
		"broad topic summaries",
		"direct raw quote",
		"I don't know",
		"Do not explain",
		"translate into Chinese",
		"markdown emphasis",
		"extra related facts",
	} {
		if !strings.Contains(query, want) {
			t.Fatalf("query missing %q:\n%s", want, query)
		}
	}
}

func TestLoCoMoStandardQAProgressWriterWritesMarkdownAndJSONL(t *testing.T) {
	tempDir := t.TempDir()
	reportPath := filepath.Join(tempDir, "locomo-standard-progress.md")
	jsonlPath := filepath.Join(tempDir, "locomo-standard-progress.jsonl")
	writer := &loCoMoStandardQAProgressWriter{options: loCoMoStandardQAProgressOptions{
		ReportPath:       reportPath,
		ResultsJSONLPath: jsonlPath,
	}}
	summary := loCoMoStandardQASummary{
		RunID: "locomo-progress",
		Model: "deepseek-v4-flash",
		Results: []loCoMoStandardQAResult{{
			SampleID: "conv-a",
			Question: loCoMoQA{
				Question:      "What did Calvin receive?",
				Answer:        "gold necklace",
				CategoryLabel: "single-hop",
			},
			Prediction: "gold necklace",
			ExactMatch: true,
			F1:         1,
		}},
	}
	err := writer.Flush(summary)
	if err != nil {
		t.Fatalf("Flush() error = %v", err)
	}
	if err := writer.Flush(summary); err != nil {
		t.Fatalf("second Flush() error = %v", err)
	}
	data, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	report := string(data)
	for _, want := range []string{
		"# LoCoMo Standard QA 评测报告",
		"- run_id：locomo-progress",
		"- exact_match：1/1 100.00%",
		"### 01 What did Calvin receive?",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("progress report missing %q:\n%s", want, report)
		}
	}
	jsonlData, err := os.ReadFile(jsonlPath)
	if err != nil {
		t.Fatalf("ReadFile(jsonl) error = %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(jsonlData)), "\n")
	if len(lines) != 1 {
		t.Fatalf("jsonl lines = %d, want 1:\n%s", len(lines), string(jsonlData))
	}
	var row loCoMoStandardQAJSONLResult
	if err := json.Unmarshal([]byte(lines[0]), &row); err != nil {
		t.Fatalf("jsonl row unmarshal error = %v", err)
	}
	if row.RunID != "locomo-progress" || row.Question != "What did Calvin receive?" || !row.ExactMatch || row.TokenF1 != 1 {
		t.Fatalf("unexpected jsonl row: %+v", row)
	}
}

func TestRenderLoCoMoStandardQAReportIncludesOfficialMetrics(t *testing.T) {
	report := renderLoCoMoStandardQAReport(loCoMoStandardQASummary{
		RunID:         "locomo-standard-test",
		GitCommit:     "abc1234",
		DatasetSource: "testdata/locomo.json",
		DatasetSHA256: "abc123",
		Model:         "deepseek-v4-flash",
		SampleLimit:   0,
		QALimit:       0,
		MinF1:         80,
		MinEM:         40,
		Results: []loCoMoStandardQAResult{
			{SampleID: "conv-a", Question: loCoMoQA{Question: "q1", Answer: "gold necklace", CategoryLabel: "open-domain", Evidence: []string{"D1:1"}}, Prediction: "gold necklace", ExactMatch: true, F1: 1, EvidenceText: "- D1:1：text", OrganizeDuration: time.Second, RecallDurationMS: 500},
			{SampleID: "conv-b", Question: loCoMoQA{Question: "q2", Answer: "Sweden", CategoryLabel: "single-hop"}, Prediction: "Norway", ExactMatch: false, F1: 0, OrganizeDuration: 3 * time.Second, RecallDurationMS: 1500},
		},
	})
	for _, want := range []string{
		"# LoCoMo Standard QA 评测报告",
		"- 协议：LoCoMo-QA answer prediction",
		"- sample_limit：0",
		"- qa_limit：0",
		"- exact_match：1/2 50.00%",
		"- official_f1：50.00%",
		"- open-domain：EM 1/1 100.00% / F1 100.00%",
		"- single-hop：EM 0/1 0.00% / F1 0.00%",
		"- 预测答案：gold necklace",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("standard report missing %q:\n%s", want, report)
		}
	}
}

func TestPreflightLoCoMoModelClientUsesTinyPrompt(t *testing.T) {
	client := &scriptedClient{streams: [][]llm.Chunk{{{Type: llm.ChunkText, Text: "ok"}}}}
	if err := preflightLoCoMoModelClient(context.Background(), client, "deepseek-v4-flash"); err != nil {
		t.Fatalf("preflightLoCoMoModelClient() error = %v", err)
	}
	if len(client.requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(client.requests))
	}
	request := client.requests[0]
	if request.Model != "deepseek-v4-flash" {
		t.Fatalf("model = %q, want deepseek-v4-flash", request.Model)
	}
	if len(request.Messages) != 1 || request.Messages[0].Role != domain.RoleUser {
		t.Fatalf("messages = %#v, want one user ping", request.Messages)
	}
	if !strings.Contains(messagePlainText(request.Messages[0]), "ping") {
		t.Fatalf("preflight prompt should stay tiny and explicit: %#v", request.Messages[0])
	}
}

func TestPreflightLoCoMoModelClientSurfacesProviderError(t *testing.T) {
	client := errorLLMClient{err: fmt.Errorf(`openai request failed: status=402 body={"error":{"message":"Insufficient Balance"}}`)}
	err := preflightLoCoMoModelClient(context.Background(), client, "deepseek-v4-flash")
	if err == nil {
		t.Fatal("preflightLoCoMoModelClient() should fail on provider error")
	}
	for _, want := range []string{"LoCoMo 模型预检失败", "status=402", "Insufficient Balance"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error missing %q: %v", want, err)
		}
	}
}

func TestRenderLoCoMoPreflightFailureReportKeepsRunMetadata(t *testing.T) {
	summary := loCoMoPreflightFailureSummary(
		"deepseek-v4-flash",
		"testdata/locomo.json",
		"abc123",
		[]string{"conv-44"},
		"Walking Dead",
		0,
		0,
		10,
		0,
		120,
		95,
		90,
		fmt.Errorf("LoCoMo 模型预检失败：status=402 body=Insufficient Balance"),
	)
	report := renderLoCoMoEvalReport(summary)
	for _, want := range []string{
		"- dataset_source：testdata/locomo.json",
		"- dataset_sha256：abc123",
		"- 模型：deepseek-v4-flash",
		"- sample_ids：conv-44",
		"- question_regex：Walking Dead",
		"- min_accuracy_percent：95",
		"- min_category_accuracy_percent：90",
		"- 总体准确率：0/0 0.00%",
		"- 备注：模型预检失败：LoCoMo 模型预检失败：status=402 body=Insufficient Balance",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("preflight failure report missing %q:\n%s", want, report)
		}
	}
}

func TestLoCoMoMemoryAgentLimitUsesDedicatedLongContextBudget(t *testing.T) {
	if loCoMoMemoryAgentMaxIterations <= memory.DefaultAgentMaxIterations {
		t.Fatalf("LoCoMo memory agent max iterations = %d, want > default %d", loCoMoMemoryAgentMaxIterations, memory.DefaultAgentMaxIterations)
	}
}

func TestSliceLoCoMoSamplesAndQuestionsUseOffsetBeforeLimit(t *testing.T) {
	samples := []loCoMoSample{{ID: "s0"}, {ID: "s1"}, {ID: "s2"}, {ID: "s3"}}
	filteredSamples := filterLoCoMoSamplesByID(samples, []string{"s3", "s1", "s1", ""})
	if len(filteredSamples) != 2 || filteredSamples[0].ID != "s1" || filteredSamples[1].ID != "s3" {
		t.Fatalf("filterLoCoMoSamplesByID = %#v, want dataset order s1,s3", filteredSamples)
	}
	slicedSamples := sliceLoCoMoSamples(samples, 1, 2)
	if len(slicedSamples) != 2 || slicedSamples[0].ID != "s1" || slicedSamples[1].ID != "s2" {
		t.Fatalf("sliceLoCoMoSamples = %#v, want s1,s2", slicedSamples)
	}
	if got := sliceLoCoMoSamples(samples, 9, 2); len(got) != 0 {
		t.Fatalf("sliceLoCoMoSamples offset past end = %#v, want empty", got)
	}
	questions := []loCoMoQA{{Question: "q0"}, {Question: "q1"}, {Question: "q2"}, {Question: "q3"}}
	filteredQuestions := filterLoCoMoQuestionsByRegex(questions, regexp.MustCompile(`q[13]`))
	if len(filteredQuestions) != 2 || filteredQuestions[0].Question != "q1" || filteredQuestions[1].Question != "q3" {
		t.Fatalf("filterLoCoMoQuestionsByRegex = %#v, want q1,q3", filteredQuestions)
	}
	slicedQuestions := sliceLoCoMoQuestions(questions, 2, 1)
	if len(slicedQuestions) != 1 || slicedQuestions[0].Question != "q2" {
		t.Fatalf("sliceLoCoMoQuestions = %#v, want q2", slicedQuestions)
	}
	if got := sliceLoCoMoQuestions(questions, 4, 1); len(got) != 0 {
		t.Fatalf("sliceLoCoMoQuestions offset past end = %#v, want empty", got)
	}
}

func TestFilterLoCoMoQAByEvidenceRequiresAvailableEvidence(t *testing.T) {
	questions := []loCoMoQA{
		{Question: "no evidence", Evidence: nil},
		{Question: "missing evidence", Evidence: []string{"D9:1"}},
		{Question: "available evidence", Evidence: []string{"D1:1"}},
	}
	filtered := filterLoCoMoQAByEvidence(questions, map[string]bool{"D1:1": true})
	if len(filtered) != 1 || filtered[0].Question != "available evidence" {
		t.Fatalf("filtered = %#v, want only available evidence question", filtered)
	}
}

func TestBuildLoCoMoJudgePromptUsesEvidenceWhenGoldConflicts(t *testing.T) {
	prompt := buildLoCoMoJudgePrompt(
		loCoMoQA{
			Question:      "When did Melanie run a charity race?",
			Answer:        "The sunday before 25 May 2023",
			Evidence:      []string{"D2:1"},
			CategoryLabel: "temporal",
		},
		"Melanie ran the charity race on Saturday, 20 May 2023.",
		map[string]string{
			"D2:1": "[1:14 pm on 25 May, 2023 session_2] Melanie：I ran a charity race for mental health last Saturday.",
		},
	)
	for _, want := range []string{
		"以证据原文为准",
		"gold_conflict",
		"D2:1",
		"last Saturday",
		"The sunday before 25 May 2023",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("judge prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestBuildLoCoMoJudgePromptIncludesCandidateRawEvidence(t *testing.T) {
	prompt := buildLoCoMoJudgePrompt(
		loCoMoQA{
			Question:      "What recipes has Nate made?",
			Answer:        "coconut milk icecream, chocolate and vanilla swirl",
			Evidence:      []string{"D3:4", "D4:3"},
			CategoryLabel: "single-hop",
		},
		"Nate made coconut milk icecream, dairy-free chocolate cake with berries, and chocolate and vanilla swirl. [[raw:D3:4]] [[raw:D3:12]] [[raw:D4:3]]",
		map[string]string{
			"D3:4":  "Nate：I just discovered that I can make coconut milk icecream and gave it a try.",
			"D3:12": "Nate：Well I also made a dairy-free chocolate cake with berries on it the other day.",
			"D4:3":  "Nate：I whipped up some chocolate and vanilla swirl.",
		},
	)
	for _, want := range []string{
		"候选回答中 `[[raw:...]]` 引用的原文也属于可核验证据",
		"如果候选的额外补充被候选引用证据直接支持",
		"不要只因为它不在标准 evidence 列表里判 0",
		"标准证据原文：",
		"候选引用证据原文：",
		"D3:12：Nate：Well I also made a dairy-free chocolate cake with berries on it the other day.",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("judge prompt missing candidate evidence rule %q:\n%s", want, prompt)
		}
	}
}

func TestExtractLoCoMoRawRefsDeduplicatesWikiLinks(t *testing.T) {
	got := extractLoCoMoRawRefs("普通 D3:4 不算证据，[[raw:D3:4]] 和 [[raw:D3:4]] 去重，[[raw:D4:3]] 保留。")
	want := []string{"D3:4", "D4:3"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("extractLoCoMoRawRefs = %#v, want %#v", got, want)
	}
}

func TestBuildLoCoMoJudgePromptAcceptsEvidenceEventWhenGoldSubjectConflicts(t *testing.T) {
	prompt := buildLoCoMoJudgePrompt(
		loCoMoQA{
			Question:      "What significant event happened in Sam's life towards the end of summer 2023?",
			Answer:        "He fell in love with a Canadian woman",
			Evidence:      []string{"D5:1"},
			CategoryLabel: "temporal",
		},
		"Evan went to Canada and met an awesome Canadian woman who made him feel alive.",
		map[string]string{
			"D5:1": "[7:52 pm on 7 August, 2023 session_5] Evan：Hey Sam, how's it going? Last week I went on a trip to Canada and something unreal happened - I met this awesome Canadian woman and it was like something out of a movie. She's incredible and being with her makes me feel alive.",
		},
	)
	for _, want := range []string{
		"如果标准答案、问题主体和证据 speaker 存在冲突",
		"候选回答抓住证据原文的核心事件时仍判 score=1",
		"不能因为候选回答纠正了 speaker 或主体归因就判 0",
		"gold_conflict",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("judge prompt missing subject-conflict rule %q:\n%s", want, prompt)
		}
	}
}

func TestBuildLoCoMoJudgePromptFocusesQuestionDimension(t *testing.T) {
	prompt := buildLoCoMoJudgePrompt(
		loCoMoQA{
			Question:      "When did Melanie paint a sunrise?",
			Answer:        "2022",
			Evidence:      []string{"D1:12"},
			CategoryLabel: "temporal",
		},
		"Melanie painted it in 2022.",
		map[string]string{"D1:12": "a photo of a painting of a sunset over a lake"},
	)
	for _, want := range []string{
		"按问题真正询问的维度判分",
		"when/多久/日期问题重点判断时间是否正确",
		"非核心补充描述",
		"不应判 0",
		"事件名、图片描述、形容词或旁支细节的差异不能作为判 0 的理由",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("judge prompt missing dimension focus %q:\n%s", want, prompt)
		}
	}
}

func TestBuildLoCoMoJudgePromptAcceptsTypeAnswerWhenDateConflicts(t *testing.T) {
	prompt := buildLoCoMoJudgePrompt(
		loCoMoQA{
			Question:      "What type of workout class did Maria start doing in December 2023?",
			Answer:        "aerial yoga",
			Evidence:      []string{"D1:3"},
			CategoryLabel: "open-domain",
		},
		"Maria started doing aerial yoga. The evidence date is December 2022, so the question date appears to conflict. [[raw:D1:3]]",
		map[string]string{"D1:3": "[11:01 am on 17 December, 2022 session_1] Maria：Just started doing aerial yoga, it's great."},
	)
	for _, want := range []string{
		"如果问题是 what type/what kind/什么类型这类类型题",
		"只要候选回答给出标准答案或证据支持的核心类型",
		"把日期不一致作为 gold_conflict/不确定说明",
		"仍应判 score=1",
		"不要因为候选指出数据集日期冲突就判 0",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("judge prompt missing type-date conflict rule %q:\n%s", want, prompt)
		}
	}
}

func TestParseLoCoMoDatasetKeepsSessionWhenCaptionIsArray(t *testing.T) {
	input := []byte(`[
		{
			"sample_id": "conv-real-shape",
			"conversation": {
				"speaker_a": "Caroline",
				"speaker_b": "Melanie",
				"session_1_date_time": "2023-05-07",
				"session_1": [
					{"dia_id": "D1:1", "speaker": "Caroline", "text": "I went to the support group.", "blip_caption": ["people in a room", "chairs"]}
				]
			},
			"qa": [
				{"question": "Where did Caroline go?", "answer": "support group", "evidence": ["D1:1"], "category": 1}
			]
		}
	]`)
	dataset, err := parseLoCoMoDataset(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(dataset.Samples) == 0 || len(dataset.Samples[0].Messages) == 0 {
		t.Fatalf("caption 数组不应该导致 session 被丢弃：%#v", dataset)
	}
	evidenceIDs := map[string]bool{}
	for _, message := range dataset.Samples[0].Messages {
		evidenceIDs[message.ID] = true
	}
	filtered := filterLoCoMoQAByEvidence(dataset.Samples[0].QA, evidenceIDs)
	if len(filtered) == 0 {
		t.Fatalf("带 caption 数组的消息没有进入可评测 QA，first message=%#v first qa=%#v", dataset.Samples[0].Messages[0], dataset.Samples[0].QA[0])
	}
}

func TestMemoryLoCoMoEvaluationWithConfiguredModel(t *testing.T) {
	if os.Getenv("NOCODE_MEMORY_LOCOMO_EVAL") != "1" {
		t.Skip("设置 NOCODE_MEMORY_LOCOMO_EVAL=1 后运行 LoCoMo 真实长期记忆评测")
	}
	apiKey := firstNonEmpty(os.Getenv("NOCODE_MEMORY_LOCOMO_API_KEY"), os.Getenv("NOCODE_MEMORY_EVAL_API_KEY"), os.Getenv("DEEPSEEK_API_KEY"))
	if strings.TrimSpace(apiKey) == "" {
		t.Fatal("缺少 NOCODE_MEMORY_LOCOMO_API_KEY、NOCODE_MEMORY_EVAL_API_KEY 或 DEEPSEEK_API_KEY")
	}
	model := firstNonEmpty(os.Getenv("NOCODE_MEMORY_LOCOMO_MODEL"), os.Getenv("NOCODE_MEMORY_EVAL_MODEL"), "deepseek-v4-flash")
	baseURL := firstNonEmpty(os.Getenv("NOCODE_MEMORY_LOCOMO_BASE_URL"), os.Getenv("NOCODE_MEMORY_EVAL_BASE_URL"), "https://api.deepseek.com/v1")
	minAccuracy := loCoMoEnvFloat("NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT", 0)
	minCategoryAccuracy := loCoMoEnvFloat("NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT", 0)
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_TIMEOUT_MINUTES", 90))*time.Minute)
	defer cancel()
	datasetLoad, err := loadLoCoMoDatasetWithMetadata(ctx, os.Getenv("NOCODE_MEMORY_LOCOMO_DATASET"))
	if err != nil {
		t.Fatal(err)
	}
	client := openai.Client{
		APIKey:     apiKey,
		BaseURL:    baseURL,
		HTTPClient: &http.Client{Timeout: 120 * time.Second},
	}
	if err := preflightLoCoMoModelClient(ctx, client, model); err != nil {
		summary := loCoMoPreflightFailureSummary(
			model,
			datasetLoad.Source,
			datasetLoad.SHA256,
			loCoMoEnvList("NOCODE_MEMORY_LOCOMO_SAMPLE_IDS"),
			os.Getenv("NOCODE_MEMORY_LOCOMO_QUESTION_REGEX"),
			loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET", 0),
			loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT", 1),
			loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_QA_OFFSET", 0),
			loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_QA_LIMIT", 3),
			loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT", 120),
			minAccuracy,
			minCategoryAccuracy,
			err,
		)
		report := renderLoCoMoEvalReport(summary)
		if writeErr := writeLoCoMoEvalReport(firstNonEmpty(os.Getenv("NOCODE_MEMORY_LOCOMO_REPORT"), "docs/memory-evaluation/locomo-latest.md"), report); writeErr != nil {
			t.Fatalf("%v；预检失败报告写入失败：%v", err, writeErr)
		}
		t.Fatal(err)
	}
	summary := runLoCoMoMemoryEval(
		ctx,
		client,
		model,
		datasetLoad.Dataset,
		datasetLoad.Source,
		datasetLoad.SHA256,
		loCoMoEnvList("NOCODE_MEMORY_LOCOMO_SAMPLE_IDS"),
		os.Getenv("NOCODE_MEMORY_LOCOMO_QUESTION_REGEX"),
		loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET", 0),
		loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT", 1),
		loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_QA_OFFSET", 0),
		loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_QA_LIMIT", 3),
		loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT", 120),
		minAccuracy,
		minCategoryAccuracy,
	)
	report := renderLoCoMoEvalReport(summary)
	t.Log("\n" + report)
	if err := writeLoCoMoEvalReport(firstNonEmpty(os.Getenv("NOCODE_MEMORY_LOCOMO_REPORT"), "docs/memory-evaluation/locomo-latest.md"), report); err != nil {
		t.Fatal(err)
	}
	if errors := loCoMoEvalErrors(summary); len(errors) > 0 {
		t.Fatalf("LoCoMo 评测运行失败，结果不能作为准确率使用：\n%s", strings.Join(errors, "\n"))
	}
	if failure := loCoMoEvalAccuracyFailure(summary, minAccuracy); failure != "" {
		t.Fatal(failure)
	}
	if failure := loCoMoEvalCategoryAccuracyFailure(summary, minCategoryAccuracy); failure != "" {
		t.Fatal(failure)
	}
}

func TestMemoryLoCoMoStandardQAWithConfiguredModel(t *testing.T) {
	if os.Getenv("NOCODE_MEMORY_LOCOMO_STANDARD_QA") != "1" {
		t.Skip("设置 NOCODE_MEMORY_LOCOMO_STANDARD_QA=1 后运行标准 LoCoMo-QA 评测")
	}
	apiKey := firstNonEmpty(os.Getenv("NOCODE_MEMORY_LOCOMO_API_KEY"), os.Getenv("NOCODE_MEMORY_EVAL_API_KEY"), os.Getenv("DEEPSEEK_API_KEY"))
	if strings.TrimSpace(apiKey) == "" {
		t.Fatal("缺少 NOCODE_MEMORY_LOCOMO_API_KEY、NOCODE_MEMORY_EVAL_API_KEY 或 DEEPSEEK_API_KEY")
	}
	model := firstNonEmpty(os.Getenv("NOCODE_MEMORY_LOCOMO_MODEL"), os.Getenv("NOCODE_MEMORY_EVAL_MODEL"), "deepseek-v4-flash")
	baseURL := firstNonEmpty(os.Getenv("NOCODE_MEMORY_LOCOMO_BASE_URL"), os.Getenv("NOCODE_MEMORY_EVAL_BASE_URL"), "https://api.deepseek.com/v1")
	minF1 := loCoMoEnvFloat("NOCODE_MEMORY_LOCOMO_MIN_F1_PERCENT", 0)
	minEM := loCoMoEnvFloat("NOCODE_MEMORY_LOCOMO_MIN_EM_PERCENT", 0)
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_TIMEOUT_MINUTES", 180))*time.Minute)
	defer cancel()
	datasetLoad, err := loadLoCoMoDatasetWithMetadata(ctx, os.Getenv("NOCODE_MEMORY_LOCOMO_DATASET"))
	if err != nil {
		t.Fatal(err)
	}
	client := openai.Client{
		APIKey:     apiKey,
		BaseURL:    baseURL,
		HTTPClient: &http.Client{Timeout: 120 * time.Second},
	}
	if err := preflightLoCoMoModelClient(ctx, client, model); err != nil {
		t.Fatal(err)
	}
	reportPath := firstNonEmpty(os.Getenv("NOCODE_MEMORY_LOCOMO_REPORT"), "docs/memory-evaluation/locomo-standard-qa-latest.md")
	summary := runLoCoMoStandardQA(
		ctx,
		client,
		model,
		datasetLoad.Dataset,
		datasetLoad.Source,
		datasetLoad.SHA256,
		loCoMoEnvList("NOCODE_MEMORY_LOCOMO_SAMPLE_IDS"),
		os.Getenv("NOCODE_MEMORY_LOCOMO_QUESTION_REGEX"),
		loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET", 0),
		loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT", 0),
		loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_QA_OFFSET", 0),
		loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_QA_LIMIT", 0),
		loCoMoEnvInt("NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT", 0),
		minF1,
		minEM,
		loCoMoStandardQAProgressOptions{
			ReportPath:       reportPath,
			ResultsJSONLPath: os.Getenv("NOCODE_MEMORY_LOCOMO_RESULTS_JSONL"),
		},
	)
	report := renderLoCoMoStandardQAReport(summary)
	t.Log("\n" + report)
	if err := writeLoCoMoEvalReport(reportPath, report); err != nil {
		t.Fatal(err)
	}
	if errors := loCoMoStandardQAErrors(summary); len(errors) > 0 {
		t.Fatalf("LoCoMo standard QA 评测运行失败，结果不能作为标准分数使用：\n%s", strings.Join(errors, "\n"))
	}
	if failure := loCoMoStandardQAFailure(summary); failure != "" {
		t.Fatal(failure)
	}
}

func loCoMoEnvInt(name string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func loCoMoEnvList(name string) []string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return nil
	}
	return strings.Split(value, ",")
}

func preflightLoCoMoModelClient(ctx context.Context, client llm.Client, model string) error {
	stream, err := client.Stream(ctx, llm.Request{
		Model: model,
		Messages: []domain.Message{{
			Role:    domain.RoleUser,
			Content: textContent("ping"),
		}},
	})
	if err != nil {
		return fmt.Errorf("LoCoMo 模型预检失败：%w", err)
	}
	defer stream.Close()
	if _, err := stream.Recv(); err != nil && err != io.EOF {
		return fmt.Errorf("LoCoMo 模型预检失败：%w", err)
	}
	return nil
}

type errorLLMClient struct {
	err error
}

func (c errorLLMClient) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	return nil, c.err
}

func loCoMoEnvFloat(name string, fallback float64) float64 {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return fallback
	}
	return parsed
}
