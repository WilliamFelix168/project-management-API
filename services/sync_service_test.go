package services

import (
	"testing"
	"time"

	"github.com/justynwen0/project-management-API/models"
)

func TestSortOperationsByDependency_ParentBeforeChild(t *testing.T) {
	now := time.Now().UTC()
	ops := []models.SyncOperationDTO{
		{OperationID: "op-comment", EntityType: models.EntityComment, OperationType: models.OpCreate, ClientTimestamp: now},
		{OperationID: "op-card", EntityType: models.EntityCard, OperationType: models.OpCreate, ClientTimestamp: now},
		{OperationID: "op-list", EntityType: models.EntityList, OperationType: models.OpCreate, ClientTimestamp: now},
		{OperationID: "op-board", EntityType: models.EntityBoard, OperationType: models.OpCreate, ClientTimestamp: now},
	}

	sorted := SortOperationsByDependency(ops)
	expectedOrder := []string{"op-board", "op-list", "op-card", "op-comment"}
	for i, exp := range expectedOrder {
		if sorted[i].OperationID != exp {
			t.Fatalf("position %d: expected %s, got %s", i, exp, sorted[i].OperationID)
		}
	}
}

func TestSortOperationsByDependency_DeleteChildBeforeParent(t *testing.T) {
	now := time.Now().UTC()
	ops := []models.SyncOperationDTO{
		{OperationID: "del-board", EntityType: models.EntityBoard, OperationType: models.OpDelete, ClientTimestamp: now},
		{OperationID: "del-comment", EntityType: models.EntityComment, OperationType: models.OpDelete, ClientTimestamp: now},
		{OperationID: "del-card", EntityType: models.EntityCard, OperationType: models.OpDelete, ClientTimestamp: now},
		{OperationID: "del-list", EntityType: models.EntityList, OperationType: models.OpDelete, ClientTimestamp: now},
	}

	sorted := SortOperationsByDependency(ops)
	expectedOrder := []string{"del-comment", "del-card", "del-list", "del-board"}
	for i, exp := range expectedOrder {
		if sorted[i].OperationID != exp {
			t.Fatalf("position %d: expected %s, got %s", i, exp, sorted[i].OperationID)
		}
	}
}

func TestDetectConflictsAndMerge_DisjointFieldsAutoMerge(t *testing.T) {
	base := map[string]any{
		"title":       "Build Sync",
		"description": "Old desc",
		"due_date":    "2026-12-01",
	}
	localUpdates := map[string]any{
		"description": "Updated offline by Felix",
	}
	serverRow := map[string]any{
		"title":       "Build Sync",
		"description": "Old desc",
		"due_date":    "2026-12-10", // diubah Justyn di server
	}

	conflicts, safeUpdates := DetectConflictsAndMerge(base, localUpdates, serverRow, []string{"description"})
	if len(conflicts) != 0 {
		t.Fatalf("expected 0 conflicts for disjoint fields, got %d", len(conflicts))
	}
	if safeUpdates["description"] != "Updated offline by Felix" {
		t.Fatalf("expected description to be auto-merged")
	}
}

func TestDetectConflictsAndMerge_SameFieldConflict(t *testing.T) {
	base := map[string]any{"title": "Draft"}
	localUpdates := map[string]any{"title": "Final versi Felix"}
	serverRow := map[string]any{"title": "Final versi Justyn"}

	conflicts, safeUpdates := DetectConflictsAndMerge(base, localUpdates, serverRow, []string{"title"})
	if len(conflicts) != 1 {
		t.Fatalf("expected 1 conflict on title, got %d", len(conflicts))
	}
	if conflicts[0].Field != "title" || conflicts[0].LocalValue != "Final versi Felix" || conflicts[0].ServerValue != "Final versi Justyn" {
		t.Fatalf("unexpected conflict details: %+v", conflicts[0])
	}
	if len(safeUpdates) != 0 {
		t.Fatalf("expected no safeUpdates when title conflicts")
	}
}

func TestCompositeCursorEncodeDecode(t *testing.T) {
	ts := time.Date(2026, 11, 29, 8, 15, 30, 123456789, time.UTC)
	cursor := EncodeSyncCursor(ts, 42)
	gotTS, gotID, err := DecodeSyncCursor(cursor)
	if err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if !gotTS.Equal(ts) || gotID != 42 {
		t.Fatalf("cursor mismatch: got (%v, %d), want (%v, 42)", gotTS, gotID, ts)
	}
}
