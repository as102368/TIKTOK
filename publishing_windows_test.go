package main

import (
	"testing"
	"time"
)

func TestBatchScheduleUsesSelectedOrderAndAccount(t *testing.T) {
	s := Store{
		Accounts: []Account{{ID: "account"}},
		Videos:   []Video{{ID: "first", Account: "account"}, {ID: "second", Account: "account"}},
	}
	err := applyPublishChanges(&s, "schedule", publishInput{IDs: []string{"second", "first"}, Start: "2026-11-29T09:00", Interval: 20}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if want := "2026-11-29 09:20"; s.Videos[0].Schedule != want || s.Videos[1].Schedule != "2026-11-29 09:00" {
		t.Fatalf("unexpected schedule: %+v", s.Videos)
	}
}

func TestBatchScheduleRejectsUnassignedWithoutPartialChanges(t *testing.T) {
	s := Store{
		Accounts: []Account{{ID: "account"}},
		Videos:   []Video{{ID: "first", Account: "account"}, {ID: "unassigned"}},
	}
	err := applyPublishChanges(&s, "schedule", publishInput{IDs: []string{"first", "unassigned"}, Start: "2026-11-29T09:00", Interval: 20}, time.Now())
	if err == nil || s.Videos[0].Schedule != "" {
		t.Fatalf("unassigned material should fail the whole batch: %v, %+v", err, s.Videos)
	}
}

func TestManualPublishedTimestampSurvivesRepeatAndClearsWhenReset(t *testing.T) {
	s := Store{Videos: []Video{{ID: "video", Account: "account"}}}
	at := time.Date(2026, 11, 29, 7, 16, 20, 0, time.UTC)
	in := publishInput{IDs: []string{"video"}, Status: "published"}
	if err := applyPublishChanges(&s, "status", in, at); err != nil {
		t.Fatal(err)
	}
	if err := applyPublishChanges(&s, "status", in, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if s.Videos[0].Status != "人工确认已发布" || s.Library["video"].PublishedAt != at.Format(time.RFC3339) {
		t.Fatalf("unexpected event %+v, %+v", s.Videos[0], s.Library["video"])
	}
	in.Status = "reset"
	if err := applyPublishChanges(&s, "status", in, at); err != nil {
		t.Fatal(err)
	}
	if s.Library["video"].PublishedAt != "" {
		t.Fatal("reset kept published timestamp")
	}
}

func TestBulkTagsAvoidDuplicates(t *testing.T) {
	s := Store{Videos: []Video{{ID: "video", Tags: "#旅行 #Video"}}}
	if err := applyPublishChanges(&s, "edit", publishInput{IDs: []string{"video"}, Mode: "tags", Tags: "#旅行, #video, 美食"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := s.Videos[0].Tags; got != "#旅行 #Video #美食" {
		t.Fatalf("unexpected tags %q", got)
	}
}

func TestPublicationCSVPreservesTextWhenRoundTripped(t *testing.T) {
	for _, value := range []string{"正常标题", "=HYPERLINK(\"https://example.com\")", "'=保留前导字符", "''保留两个引号", "@账号", "标题\n下一行"} {
		encoded := csvMediaCell(value)
		if decoded := csvMediaValue(encoded); decoded != value {
			t.Errorf("round trip %q produced %q", value, decoded)
		}
	}
}

func TestPublicationCSVUsesStableIDsForSharedFile(t *testing.T) {
	const path = "C:\\Videos\\shared.mp4"
	s := Store{Videos: []Video{{ID: "first", Path: path, Title: "first"}, {ID: "second", Path: path, Title: "second"}}}
	at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	ambiguous := [][]string{{"path", "title"}, {path, "T"}}
	if n, err := importPublicationCSV(&s, ambiguous, at); err == nil || n != 0 || s.Videos[0].Title != "first" || s.Videos[1].Title != "second" {
		t.Fatalf("ambiguous path should fail before updating, updated %d records and err %v", n, err)
	}
	selected := [][]string{{"id", "path", "title", "notes"}, {"second", path, "new title", "new note"}}
	if n, err := importPublicationCSV(&s, selected, at); err != nil || n != 1 {
		t.Fatalf("stable ID should update one record, updated %d records and err %v", n, err)
	}
	if s.Videos[0].Title != "first" || s.Videos[1].Title != "new title" || s.Library["second"].Notes != "new note" {
		t.Fatalf("unexpected changes after import: %+v and %+v", s.Videos, s.Library)
	}
}
