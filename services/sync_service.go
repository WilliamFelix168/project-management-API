package services

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/justynwen0/project-management-API/config"
	"github.com/justynwen0/project-management-API/models"
	"gorm.io/gorm"
)

// ============================================================================
// SyncService — Offline Mode & Automatic Synchronization (fitur tambahan),
// mengikuti template v2 (PostgreSQL adapted).
//
// Kontrak sync memakai public_id (UUID) sebagai ID yang dipertukarkan
// dengan klien; internal_id (BIGINT) hanya menjadi tie-break cursor pull
// komposit (updated_at, internal_id). Pemetaan entitas:
//   - "board"   -> boards   (di aplikasi ini board adalah project)
//   - "list"    -> lists
//   - "card"    -> cards
//   - "comment" -> comments
//
// Kolom version/updated_at pada keempat tabel dinaikkan oleh trigger
// database (migrasi 000018) pada setiap UPDATE, jadi service ini TIDAK
// menulis version/updated_at secara manual: version baru selalu
// version lama + 1 setelah satu statement UPDATE berhasil.
//
// Service ini hanya MENAMBAH endpoint baru; tidak ada perilaku endpoint
// existing yang diubah.
// ============================================================================

type SyncService interface {
	PushOperations(ctx context.Context, userPublicID string, req models.SyncPushRequest) (*models.SyncPushResponse, error)
	PullChanges(ctx context.Context, userPublicID string, cursor string, boardIDFilter string, limit int) (*models.SyncPullResponse, error)
	GetSyncStatus(ctx context.Context) (*models.SyncStatusResponse, error)
	HealthOK(ctx context.Context) bool
}

type syncService struct{}

func NewSyncService() SyncService {
	return &syncService{}
}

// syncUser adalah identitas pemanggil yang diresolusi dari JWT (pub_id).
type syncUser struct {
	InternalID int64
	PublicID   string
	Name       string
}

func (s *syncService) loadUser(db *gorm.DB, publicID string) (*syncUser, error) {
	var row struct {
		InternalID int64  `gorm:"column:internal_id"`
		Name       string `gorm:"column:name"`
	}
	if err := db.Table("users").Select("internal_id, name").
		Where("public_id = ?", publicID).Take(&row).Error; err != nil {
		return nil, err
	}
	return &syncUser{InternalID: row.InternalID, PublicID: publicID, Name: row.Name}, nil
}

// EntityDependencyRank: board (1) -> list (2) -> card (3) -> comment (4).
func EntityDependencyRank(t models.EntityType) int {
	switch t {
	case models.EntityBoard:
		return 1
	case models.EntityList:
		return 2
	case models.EntityCard:
		return 3
	case models.EntityComment:
		return 4
	default:
		return 99
	}
}

// SortOperationsByDependency orders CREATE/UPDATE parent-first and DELETE child-first.
func SortOperationsByDependency(ops []models.SyncOperationDTO) []models.SyncOperationDTO {
	sorted := make([]models.SyncOperationDTO, len(ops))
	copy(sorted, ops)
	sort.SliceStable(sorted, func(i, j int) bool {
		if (sorted[i].OperationType == models.OpDelete) != (sorted[j].OperationType == models.OpDelete) {
			return sorted[i].OperationType != models.OpDelete
		}
		ri := EntityDependencyRank(sorted[i].EntityType)
		rj := EntityDependencyRank(sorted[j].EntityType)
		if sorted[i].OperationType == models.OpDelete {
			return ri > rj
		}
		if ri != rj {
			return ri < rj
		}
		return sorted[i].ClientTimestamp.Before(sorted[j].ClientTimestamp)
	})
	return sorted
}

// ---------------------------------------------------------------------------
// PUSH
// ---------------------------------------------------------------------------

func (s *syncService) PushOperations(ctx context.Context, userPublicID string, req models.SyncPushRequest) (*models.SyncPushResponse, error) {
	db := config.DB.WithContext(ctx)
	user, err := s.loadUser(db, userPublicID)
	if err != nil {
		return nil, fmt.Errorf("user tidak ditemukan: %w", err)
	}

	sortedOps := SortOperationsByDependency(req.Operations)
	idMappings := make(map[string]string)
	failedLocalIDs := make(map[string]bool)

	resp := &models.SyncPushResponse{
		ServerTime: time.Now().UTC(),
		IDMappings: idMappings,
		Results:    make([]models.SyncOperationResult, 0, len(sortedOps)),
	}

	for _, op := range sortedOps {
		if op.ParentLocalID != nil && failedLocalIDs[*op.ParentLocalID] {
			resp.Results = append(resp.Results, syncErrorResult(op, "DEPENDENCY_FAILED", "Parent entity failed to sync; deferred until parent succeeds."))
			resp.ErrorCount++
			failedLocalIDs[op.EntityLocalID] = true
			continue
		}
		if op.ParentLocalID != nil {
			if mappedParent, ok := idMappings[*op.ParentLocalID]; ok {
				op.ParentPublicID = &mappedParent
			}
		}
		if op.BoardLocalID != "" {
			if mappedBoard, ok := idMappings[op.BoardLocalID]; ok {
				op.BoardPublicID = mappedBoard
			}
		}
		if op.EntityPublicID == nil || *op.EntityPublicID == "" {
			if mappedSelf, ok := idMappings[op.EntityLocalID]; ok {
				op.EntityPublicID = &mappedSelf
			}
		}

		result := s.processSingleOperation(ctx, user, op)
		resp.Results = append(resp.Results, result)

		switch result.Status {
		case models.ResultApplied:
			resp.AppliedCount++
			if result.EntityPublicID != "" {
				idMappings[op.EntityLocalID] = result.EntityPublicID
			}
		case models.ResultMerged:
			resp.MergedCount++
			if result.EntityPublicID != "" {
				idMappings[op.EntityLocalID] = result.EntityPublicID
			}
		case models.ResultDuplicate:
			if result.EntityPublicID != "" {
				idMappings[op.EntityLocalID] = result.EntityPublicID
			}
		case models.ResultConflict:
			resp.ConflictCount++
			failedLocalIDs[op.EntityLocalID] = true
		default:
			resp.ErrorCount++
			failedLocalIDs[op.EntityLocalID] = true
		}
	}

	return resp, nil
}

func (s *syncService) processSingleOperation(ctx context.Context, user *syncUser, op models.SyncOperationDTO) models.SyncOperationResult {
	if strings.TrimSpace(op.IdempotencyKey) == "" {
		return syncErrorResult(op, "MISSING_IDEMPOTENCY_KEY", "idempotency_key is required.")
	}
	if op.OperationType == models.OpCreate && strings.TrimSpace(op.EntityLocalID) == "" {
		return syncErrorResult(op, "MISSING_LOCAL_ID", "entity_local_id is required for CREATE.")
	}

	var result models.SyncOperationResult

	err := config.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// A. Idempotency check (per user, sesuai template v2)
		var existingKey models.SyncIdempotencyKey
		if err := tx.Where("idempotency_key = ? AND user_public_id = ?", op.IdempotencyKey, user.PublicID).
			First(&existingKey).Error; err == nil {
			var cached models.SyncOperationResult
			if jsonErr := json.Unmarshal(existingKey.ResponseJSON, &cached); jsonErr == nil {
				cached.Status = models.ResultDuplicate
				result = cached
				return nil
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// B. Authorization: user harus owner/member board terkait
		//    (kecuali CREATE board — pembuat otomatis menjadi owner).
		if !(op.EntityType == models.EntityBoard && op.OperationType == models.OpCreate) {
			boardPublicID, entityMissing := s.resolveBoardPublicID(tx, op)
			if entityMissing {
				// UPDATE/DELETE of a row that does not exist: nothing to authorize and
				// nothing to leak. The handler returns its not-found result; drop the
				// client-supplied board id so the activity log cannot use it.
				op.BoardPublicID = ""
			} else {
				if boardPublicID == "" {
					result = syncErrorResult(op, "UNRESOLVED_BOARD", "Tidak dapat menentukan board untuk operasi ini.")
					return nil
				}
				allowed, authErr := s.canAccessBoard(tx, user, boardPublicID)
				if authErr != nil {
					return authErr
				}
				if !allowed {
					result = syncErrorResult(op, "FORBIDDEN", "You do not have permission to modify this board.")
					return nil
				}
				op.BoardPublicID = boardPublicID
			}
		}

		// C. Execute
		switch op.OperationType {
		case models.OpCreate:
			result = s.handleCreate(tx, user, op)
		case models.OpUpdate:
			result = s.handleUpdate(tx, user, op)
		case models.OpDelete:
			result = s.handleDelete(tx, user, op)
		default:
			result = syncErrorResult(op, "INVALID_OPERATION", fmt.Sprintf("Unsupported operation type: %s", op.OperationType))
		}

		// D. Persist idempotency key + official activity log (transaksional)
		if result.Status == models.ResultApplied || result.Status == models.ResultMerged {
			raw, _ := json.Marshal(result)
			var pubPtr *string
			if result.EntityPublicID != "" {
				p := result.EntityPublicID
				pubPtr = &p
			}
			keyRow := models.SyncIdempotencyKey{
				IdempotencyKey: op.IdempotencyKey,
				UserPublicID:   user.PublicID,
				EntityType:     string(op.EntityType),
				OperationType:  string(op.OperationType),
				EntityPublicID: pubPtr,
				Status:         string(result.Status),
				ResponseJSON:   raw,
				CreatedAt:      time.Now().UTC(),
				ExpiresAt:      time.Now().UTC().Add(14 * 24 * time.Hour),
			}
			if err := tx.Create(&keyRow).Error; err != nil {
				return err
			}
			s.recordOfficialActivity(tx, user, op, result)
		}
		return nil
	})

	if err != nil {
		return syncErrorResult(op, "INTERNAL_ERROR", err.Error())
	}
	return result
}

// canAccessBoard mengikuti aturan visibilitas existing aplikasi ini:
// owner board ATAU tercatat di board_members.
func (s *syncService) canAccessBoard(tx *gorm.DB, user *syncUser, boardPublicID string) (bool, error) {
	var count int64
	err := tx.Table("boards").
		Where("public_id = ? AND (owner_public_id = ? OR internal_id IN (SELECT board_internal_id FROM board_members WHERE user_internal_id = ?))",
			boardPublicID, user.PublicID, user.InternalID).
		Count(&count).Error
	return count > 0, err
}

// resolveBoardPublicID derives the authorizing board from stored rows only; the
// client-supplied op.BoardPublicID is never trusted. entityMissing is true only
// for UPDATE/DELETE whose target row does not exist.
func (s *syncService) resolveBoardPublicID(tx *gorm.DB, op models.SyncOperationDTO) (boardPublicID string, entityMissing bool) {
	boardFromList := func(listPublicID string) string {
		var row struct {
			BoardPublicID string `gorm:"column:board_public_id"`
		}
		if err := tx.Table("lists").Select("board_public_id").
			Where("public_id = ?", listPublicID).Take(&row).Error; err == nil {
			return row.BoardPublicID
		}
		return ""
	}
	boardFromCard := func(cardPublicID string) string {
		var row struct {
			BoardPublicID string `gorm:"column:board_public_id"`
		}
		if err := tx.Table("cards").
			Joins("JOIN lists ON lists.internal_id = cards.list_internal_id").
			Select("lists.board_public_id AS board_public_id").
			Where("cards.public_id = ?", cardPublicID).Take(&row).Error; err == nil {
			return row.BoardPublicID
		}
		return ""
	}
	boardFromComment := func(commentPublicID string) string {
		var row struct {
			BoardPublicID string `gorm:"column:board_public_id"`
		}
		if err := tx.Table("comments").
			Joins("JOIN cards ON cards.internal_id = comments.card_internal_id").
			Joins("JOIN lists ON lists.internal_id = cards.list_internal_id").
			Select("lists.board_public_id AS board_public_id").
			Where("comments.public_id = ?", commentPublicID).Take(&row).Error; err == nil {
			return row.BoardPublicID
		}
		return ""
	}

	entityID, parentID := "", ""
	if op.EntityPublicID != nil {
		entityID = *op.EntityPublicID
	}
	if op.ParentPublicID != nil {
		parentID = *op.ParentPublicID
	}
	create := op.OperationType == models.OpCreate

	// existing maps the board found for an UPDATE/DELETE target to the return values.
	existing := func(board string) (string, bool) {
		if entityID == "" {
			return "", false
		}
		return board, board == ""
	}

	switch op.EntityType {
	case models.EntityBoard:
		if entityID == "" {
			return "", false
		}
		var n int64
		if err := tx.Table("boards").Where("public_id = ?", entityID).Count(&n).Error; err != nil {
			return "", false
		}
		if n == 0 {
			return "", true
		}
		return entityID, false
	case models.EntityList:
		if create {
			if parentID == "" {
				return "", false
			}
			var n int64
			if err := tx.Table("boards").Where("public_id = ? AND deleted_at IS NULL", parentID).Count(&n).Error; err != nil || n == 0 {
				return "", false
			}
			return parentID, false
		}
		return existing(boardFromList(entityID))
	case models.EntityCard:
		if create {
			if parentID == "" {
				return "", false
			}
			return boardFromList(parentID), false
		}
		return existing(boardFromCard(entityID))
	case models.EntityComment:
		if create {
			if parentID == "" {
				return "", false
			}
			return boardFromCard(parentID), false
		}
		return existing(boardFromComment(entityID))
	}
	return "", false
}

func syncTableForEntity(t models.EntityType) (string, error) {
	switch t {
	case models.EntityBoard:
		return "boards", nil
	case models.EntityList:
		return "lists", nil
	case models.EntityCard:
		return "cards", nil
	case models.EntityComment:
		return "comments", nil
	default:
		return "", fmt.Errorf("unknown entity type: %s", t)
	}
}

// syncFieldWhitelist membatasi kolom yang boleh ditulis klien per entitas,
// agar payload tidak bisa menyuntikkan kolom internal (internal_id,
// owner, foreign key internal, dsb).
func syncFieldWhitelist(t models.EntityType) map[string]bool {
	switch t {
	case models.EntityBoard:
		return map[string]bool{"title": true, "description": true, "due_date": true}
	case models.EntityList:
		return map[string]bool{"title": true, "position": true}
	case models.EntityCard:
		return map[string]bool{"title": true, "description": true, "due_date": true, "position": true}
	case models.EntityComment:
		return map[string]bool{"message": true}
	default:
		return map[string]bool{}
	}
}

func filterSyncPayload(t models.EntityType, payload map[string]any) map[string]any {
	allowed := syncFieldWhitelist(t)
	out := make(map[string]any, len(payload))
	for k, v := range payload {
		if allowed[k] {
			out[k] = coerceSyncValue(k, v)
		}
	}
	return out
}

func coerceSyncValue(field string, v any) any {
	switch field {
	case "position":
		if f, ok := v.(float64); ok {
			return int64(f)
		}
	case "due_date":
		if str, ok := v.(string); ok && str != "" {
			if parsed, err := time.Parse(time.RFC3339, str); err == nil {
				return parsed
			}
		}
	}
	return v
}

// lastModifiedFieldsJSON mengembalikan JSON array nama field yang diubah
// klien, untuk kolom last_modified_fields (boards & cards, template v2).
func lastModifiedFieldsJSON(op models.SyncOperationDTO) string {
	fields := op.ChangedFields
	if len(fields) == 0 {
		for k := range op.Payload {
			if syncFieldWhitelist(op.EntityType)[k] {
				fields = append(fields, k)
			}
		}
	}
	raw, _ := json.Marshal(fields)
	return string(raw)
}

func (s *syncService) handleCreate(tx *gorm.DB, user *syncUser, op models.SyncOperationDTO) models.SyncOperationResult {
	table, err := syncTableForEntity(op.EntityType)
	if err != nil {
		return syncErrorResult(op, "INVALID_ENTITY", err.Error())
	}

	// Guard duplikat via client_local_id
	existing := map[string]any{}
	if err := tx.Table(table).Where("client_local_id = ?", op.EntityLocalID).Take(&existing).Error; err == nil {
		norm := normalizeSyncRow(existing)
		return models.SyncOperationResult{
			OperationID:    op.OperationID,
			Status:         models.ResultDuplicate,
			EntityType:     op.EntityType,
			EntityLocalID:  op.EntityLocalID,
			EntityPublicID: stringVal(norm["public_id"]),
			NewVersion:     toInt64Val(norm["version"]),
			ServerRecord:   norm,
		}
	}

	now := time.Now().UTC()
	newPublicID := uuid.NewString()
	record := filterSyncPayload(op.EntityType, op.Payload)
	record["public_id"] = newPublicID
	record["client_local_id"] = op.EntityLocalID
	record["version"] = int64(1)
	record["created_at"] = now
	record["updated_at"] = now

	var parentInternalID int64
	switch op.EntityType {
	case models.EntityBoard:
		record["owner_internal_id"] = user.InternalID
		record["owner_public_id"] = user.PublicID
	case models.EntityList:
		if op.ParentPublicID == nil || *op.ParentPublicID == "" {
			return syncErrorResult(op, "MISSING_PARENT", "List harus memiliki board induk.")
		}
		var board struct {
			InternalID int64 `gorm:"column:internal_id"`
		}
		if err := tx.Table("boards").Select("internal_id").
			Where("public_id = ? AND deleted_at IS NULL", *op.ParentPublicID).Take(&board).Error; err != nil {
			return syncErrorResult(op, "PARENT_NOT_FOUND", "Board induk tidak ditemukan.")
		}
		record["board_internal_id"] = board.InternalID
		parentInternalID = board.InternalID
		record["board_public_id"] = *op.ParentPublicID
	case models.EntityCard:
		if op.ParentPublicID == nil || *op.ParentPublicID == "" {
			return syncErrorResult(op, "MISSING_PARENT", "Card harus memiliki list induk.")
		}
		var list struct {
			InternalID int64 `gorm:"column:internal_id"`
		}
		if err := tx.Table("lists").Select("internal_id").
			Where("public_id = ? AND deleted_at IS NULL", *op.ParentPublicID).Take(&list).Error; err != nil {
			return syncErrorResult(op, "PARENT_NOT_FOUND", "List induk tidak ditemukan.")
		}
		record["list_internal_id"] = list.InternalID
		parentInternalID = list.InternalID
	case models.EntityComment:
		if op.ParentPublicID == nil || *op.ParentPublicID == "" {
			return syncErrorResult(op, "MISSING_PARENT", "Comment harus memiliki card induk.")
		}
		var card struct {
			InternalID int64 `gorm:"column:internal_id"`
		}
		if err := tx.Table("cards").Select("internal_id").
			Where("public_id = ? AND deleted_at IS NULL", *op.ParentPublicID).Take(&card).Error; err != nil {
			return syncErrorResult(op, "PARENT_NOT_FOUND", "Card induk tidak ditemukan.")
		}
		record["card_internal_id"] = card.InternalID
		record["user_internal_id"] = user.InternalID
		if strings.TrimSpace(stringVal(op.Payload["message"])) == "" {
			return syncErrorResult(op, "VALIDATION_FAILED", "Comment message must not be empty.")
		}
	}

	if err := tx.Table(table).Create(&record).Error; err != nil {
		return syncErrorResult(op, "CREATE_FAILED", err.Error())
	}

	// Append to the ordering row so the new list/card shows up in REST listings.
	var posErr error
	switch op.EntityType {
	case models.EntityList:
		posErr = tx.Exec("INSERT INTO list_positions (board_internal_id, list_order) VALUES (?, ARRAY[?::uuid]) ON CONFLICT (board_internal_id) DO UPDATE SET list_order = array_append(list_positions.list_order, ?::uuid)",
			parentInternalID, newPublicID, newPublicID).Error
	case models.EntityCard:
		posErr = tx.Exec("INSERT INTO card_positions (list_internal_id, card_order) VALUES (?, ARRAY[?::uuid]) ON CONFLICT (list_internal_id) DO UPDATE SET card_order = array_append(card_positions.card_order, ?::uuid)",
			parentInternalID, newPublicID, newPublicID).Error
	}
	if posErr != nil {
		return syncErrorResult(op, "CREATE_FAILED", posErr.Error())
	}

	return models.SyncOperationResult{
		OperationID:    op.OperationID,
		Status:         models.ResultApplied,
		EntityType:     op.EntityType,
		EntityLocalID:  op.EntityLocalID,
		EntityPublicID: newPublicID,
		NewVersion:     1,
		ServerRecord:   normalizeSyncRow(record),
	}
}

func (s *syncService) handleUpdate(tx *gorm.DB, user *syncUser, op models.SyncOperationDTO) models.SyncOperationResult {
	table, err := syncTableForEntity(op.EntityType)
	if err != nil {
		return syncErrorResult(op, "INVALID_ENTITY", err.Error())
	}
	if op.EntityPublicID == nil || *op.EntityPublicID == "" {
		return syncErrorResult(op, "MISSING_PUBLIC_ID", "Cannot update entity without public_id.")
	}

	serverRow := map[string]any{}
	if err := tx.Table(table).Where("public_id = ?", *op.EntityPublicID).Take(&serverRow).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.SyncOperationResult{
				OperationID:    op.OperationID,
				Status:         models.ResultConflict,
				EntityType:     op.EntityType,
				EntityLocalID:  op.EntityLocalID,
				EntityPublicID: *op.EntityPublicID,
				ConflictType:   "delete_update_conflict",
				ErrorMessage:   "Record was permanently deleted on the server.",
			}
		}
		return syncErrorResult(op, "READ_FAILED", err.Error())
	}
	serverRow = normalizeSyncRow(serverRow)

	// Checked before the deleted_at branch so another user's server_record is never returned.
	if op.EntityType == models.EntityComment {
		if toInt64Val(serverRow["user_internal_id"]) != user.InternalID {
			return syncErrorResult(op, "FORBIDDEN", "You can only modify your own comments.")
		}
		if msg, ok := op.Payload["message"]; ok && strings.TrimSpace(stringVal(msg)) == "" {
			return syncErrorResult(op, "VALIDATION_FAILED", "Comment message must not be empty.")
		}
	}

	if serverRow["deleted_at"] != nil {
		return models.SyncOperationResult{
			OperationID:    op.OperationID,
			Status:         models.ResultConflict,
			EntityType:     op.EntityType,
			EntityLocalID:  op.EntityLocalID,
			EntityPublicID: *op.EntityPublicID,
			NewVersion:     toInt64Val(serverRow["version"]),
			ServerRecord:   serverRow,
			ConflictType:   "delete_update_conflict",
			ErrorMessage:   "Record was deleted by another team member while you were offline.",
		}
	}

	currentVersion := toInt64Val(serverRow["version"])
	updates := filterSyncPayload(op.EntityType, op.Payload)

	// Perpindahan list untuk card: payload list_id (public_id) diterjemahkan
	// menjadi list_internal_id oleh server. Bila list tujuan baru saja
	// tersinkron pada batch yang sama, payload belum membawa list_id —
	// gunakan parent_public_id hasil pemetaan ID lokal->server.
	if op.EntityType == models.EntityCard {
		listPublicID := ""
		if rawListID, ok := op.Payload["list_id"]; ok {
			if s, ok := rawListID.(string); ok {
				listPublicID = s
			}
		}
		if listPublicID == "" && op.ParentPublicID != nil {
			for _, f := range op.ChangedFields {
				if f == "list_id" {
					listPublicID = *op.ParentPublicID
				}
			}
		}
		if listPublicID != "" {
			var list struct {
				InternalID    int64  `gorm:"column:internal_id"`
				BoardPublicID string `gorm:"column:board_public_id"`
			}
			if err := tx.Table("lists").Select("internal_id, board_public_id").
				Where("public_id = ? AND deleted_at IS NULL", listPublicID).Take(&list).Error; err != nil {
				return syncErrorResult(op, "PARENT_NOT_FOUND", "List tujuan tidak ditemukan.")
			}
			if list.BoardPublicID != op.BoardPublicID {
				return syncErrorResult(op, "FORBIDDEN", "Target list belongs to another board.")
			}
			updates["list_internal_id"] = list.InternalID
		}
	}

	// Catat field yang terakhir diubah (boards & cards memiliki kolomnya).
	if op.EntityType == models.EntityBoard || op.EntityType == models.EntityCard {
		updates["last_modified_fields"] = lastModifiedFieldsJSON(op)
	}

	applyUpdates := func(upd map[string]any) error {
		// version & updated_at dinaikkan trigger database (migrasi 000018).
		return tx.Table(table).
			Where("public_id = ? AND version = ?", *op.EntityPublicID, currentVersion).
			Updates(upd).Error
	}

	// Fast path: tidak ada modifikasi bersamaan di server.
	if op.BaseVersion == currentVersion {
		if len(updates) > 0 {
			res := tx.Table(table).
				Where("public_id = ? AND version = ?", *op.EntityPublicID, currentVersion).
				Updates(updates)
			if res.Error != nil {
				return syncErrorResult(op, "UPDATE_FAILED", res.Error.Error())
			}
			if res.RowsAffected == 0 {
				return syncErrorResult(op, "CONCURRENT_WRITE", "Concurrent update detected; please retry.")
			}
		}
		mergedRecord := copySyncMap(serverRow)
		for k, v := range updates {
			mergedRecord[k] = v
		}
		mergedRecord["version"] = currentVersion + 1
		return models.SyncOperationResult{
			OperationID:    op.OperationID,
			Status:         models.ResultApplied,
			EntityType:     op.EntityType,
			EntityLocalID:  op.EntityLocalID,
			EntityPublicID: *op.EntityPublicID,
			NewVersion:     currentVersion + 1,
			ServerRecord:   mergedRecord,
		}
	}

	// Version mismatch: coba auto-merge per field memakai BaseSnapshot.
	conflicts, safeUpdates := DetectConflictsAndMerge(op.BaseSnapshot, updates, serverRow, op.ChangedFields)
	if len(conflicts) > 0 {
		return models.SyncOperationResult{
			OperationID:    op.OperationID,
			Status:         models.ResultConflict,
			EntityType:     op.EntityType,
			EntityLocalID:  op.EntityLocalID,
			EntityPublicID: *op.EntityPublicID,
			NewVersion:     currentVersion,
			ServerRecord:   serverRow,
			Conflicts:      conflicts,
			ConflictType:   "field_conflict",
			ErrorMessage:   "Conflicting changes detected on the same field(s).",
		}
	}

	if op.EntityType == models.EntityBoard || op.EntityType == models.EntityCard {
		safeUpdates["last_modified_fields"] = lastModifiedFieldsJSON(op)
	}
	if len(safeUpdates) > 0 {
		if err := applyUpdates(safeUpdates); err != nil {
			return syncErrorResult(op, "MERGE_FAILED", err.Error())
		}
	}
	mergedRecord := copySyncMap(serverRow)
	for k, v := range safeUpdates {
		mergedRecord[k] = v
	}
	mergedRecord["version"] = currentVersion + 1
	return models.SyncOperationResult{
		OperationID:    op.OperationID,
		Status:         models.ResultMerged,
		EntityType:     op.EntityType,
		EntityLocalID:  op.EntityLocalID,
		EntityPublicID: *op.EntityPublicID,
		NewVersion:     currentVersion + 1,
		ServerRecord:   mergedRecord,
	}
}

func (s *syncService) handleDelete(tx *gorm.DB, user *syncUser, op models.SyncOperationDTO) models.SyncOperationResult {
	table, err := syncTableForEntity(op.EntityType)
	if err != nil {
		return syncErrorResult(op, "INVALID_ENTITY", err.Error())
	}
	if op.EntityPublicID == nil || *op.EntityPublicID == "" {
		return syncErrorResult(op, "MISSING_PUBLIC_ID", "Cannot delete entity without public_id.")
	}

	serverRow := map[string]any{}
	if err := tx.Table(table).Where("public_id = ?", *op.EntityPublicID).Take(&serverRow).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.SyncOperationResult{
				OperationID:    op.OperationID,
				Status:         models.ResultApplied,
				EntityType:     op.EntityType,
				EntityLocalID:  op.EntityLocalID,
				EntityPublicID: *op.EntityPublicID,
			}
		}
		return syncErrorResult(op, "READ_FAILED", err.Error())
	}
	serverRow = normalizeSyncRow(serverRow)

	if op.EntityType == models.EntityComment && toInt64Val(serverRow["user_internal_id"]) != user.InternalID {
		return syncErrorResult(op, "FORBIDDEN", "You can only modify your own comments.")
	}

	currentVersion := toInt64Val(serverRow["version"])
	if serverRow["deleted_at"] == nil && op.BaseVersion > 0 && currentVersion > op.BaseVersion {
		return models.SyncOperationResult{
			OperationID:    op.OperationID,
			Status:         models.ResultConflict,
			EntityType:     op.EntityType,
			EntityLocalID:  op.EntityLocalID,
			EntityPublicID: *op.EntityPublicID,
			NewVersion:     currentVersion,
			ServerRecord:   serverRow,
			ConflictType:   "delete_update_conflict",
			ErrorMessage:   "Another team member updated this record while you deleted it offline.",
		}
	}

	now := time.Now().UTC()
	if err := tx.Table(table).Where("public_id = ?", *op.EntityPublicID).
		Updates(map[string]any{"deleted_at": now}).Error; err != nil {
		return syncErrorResult(op, "DELETE_FAILED", err.Error())
	}

	return models.SyncOperationResult{
		OperationID:    op.OperationID,
		Status:         models.ResultApplied,
		EntityType:     op.EntityType,
		EntityLocalID:  op.EntityLocalID,
		EntityPublicID: *op.EntityPublicID,
		NewVersion:     currentVersion + 1,
	}
}

// DetectConflictsAndMerge membandingkan baseSnapshot, localUpdates, dan
// serverRow. Mengembalikan field yang konflik (server & lokal sama-sama
// mengubah field yang sama dengan nilai berbeda) dan safeUpdates (field
// yang hanya diubah lokal sehingga aman digabung otomatis).
func DetectConflictsAndMerge(
	baseSnapshot map[string]any,
	localUpdates map[string]any,
	serverRow map[string]any,
	changedFields []string,
) ([]models.FieldConflict, map[string]any) {
	conflicts := make([]models.FieldConflict, 0)
	safeUpdates := make(map[string]any)

	fieldsToCheck := changedFields
	if len(fieldsToCheck) == 0 {
		for k := range localUpdates {
			fieldsToCheck = append(fieldsToCheck, k)
		}
	}

	for _, field := range fieldsToCheck {
		localVal, exists := localUpdates[field]
		if !exists {
			continue
		}
		serverVal := serverRow[field]
		baseVal := baseSnapshot[field]

		if syncValuesEqual(localVal, serverVal) {
			continue
		}
		if baseSnapshot != nil && syncValuesEqual(baseVal, serverVal) {
			safeUpdates[field] = localVal
			continue
		}
		conflicts = append(conflicts, models.FieldConflict{
			Field:       field,
			BaseValue:   baseVal,
			LocalValue:  localVal,
			ServerValue: serverVal,
		})
	}

	return conflicts, safeUpdates
}

// recordOfficialActivity menulis log resmi Team Activity Feed untuk mutasi
// sync yang berhasil, di dalam transaksi yang sama dengan idempotency key.
// Dedup lapis dua: kolom client_operation_id (migrasi 000018, unik parsial)
// dicek sebelum insert dan diisi pada baris yang dibuat.
func (s *syncService) recordOfficialActivity(tx *gorm.DB, user *syncUser, op models.SyncOperationDTO, result models.SyncOperationResult) {
	boardPublicID := op.BoardPublicID
	if op.EntityType == models.EntityBoard {
		boardPublicID = result.EntityPublicID
	}
	if boardPublicID == "" {
		return
	}

	var board struct {
		InternalID int64 `gorm:"column:internal_id"`
	}
	if err := tx.Table("boards").Select("internal_id").
		Where("public_id = ?", boardPublicID).Take(&board).Error; err != nil {
		return
	}

	// Cegah log ganda untuk operasi yang sama.
	var existing int64
	if err := tx.Table("project_activity_logs").
		Where("client_operation_id = ?", op.OperationID).
		Count(&existing).Error; err == nil && existing > 0 {
		return
	}

	actionType, verb := syncActivityAction(op)
	entityName := syncEntityDisplayName(op, result)
	description := strings.TrimSpace(fmt.Sprintf("%s %s %s", user.Name, verb, entityName))

	boardUUID, err := uuid.Parse(boardPublicID)
	if err != nil {
		return
	}
	userUUID, err := uuid.Parse(user.PublicID)
	if err != nil {
		return
	}

	entry := models.ProjectActivityLog{
		BoardInternalID: board.InternalID,
		BoardPublicID:   boardUUID,
		UserInternalID:  user.InternalID,
		UserPublicID:    userUUID,
		ActionType:      actionType,
		Description:     description,
		Metadata: models.SanitizeMetadata(map[string]any{
			"client_operation_id": op.OperationID,
			"source":              "offline_sync",
			"entity_name":         strings.Trim(entityName, `"`),
		}),
	}
	if err := tx.Create(&entry).Error; err != nil {
		return
	}
	// Isi kolom client_operation_id (model existing belum memiliki field ini).
	_ = tx.Exec("UPDATE project_activity_logs SET client_operation_id = ? WHERE public_id = ?",
		op.OperationID, entry.PublicID).Error
}

func syncActivityAction(op models.SyncOperationDTO) (models.ActionType, string) {
	switch op.EntityType {
	case models.EntityBoard:
		switch op.OperationType {
		case models.OpCreate:
			return models.ActionProjectCreated, "membuat project"
		case models.OpDelete:
			// Tidak ada action project_deleted di kosakata feed existing;
			// gunakan project_updated + penanda di metadata/deskripsi.
			return models.ActionProjectUpdated, "menghapus project"
		default:
			return models.ActionProjectUpdated, "memperbarui project"
		}
	case models.EntityList:
		switch op.OperationType {
		case models.OpCreate:
			return models.ActionListCreated, "membuat list"
		case models.OpDelete:
			return models.ActionListDeleted, "menghapus list"
		default:
			return models.ActionListUpdated, "memperbarui list"
		}
	case models.EntityComment:
		// Kosakata feed existing belum memiliki action komentar; string baru
		// ini dirender FE dengan ikon fallback + deskripsi.
		switch op.OperationType {
		case models.OpCreate:
			return models.ActionType("comment_created"), "menambahkan komentar pada kartu"
		case models.OpDelete:
			return models.ActionType("comment_deleted"), "menghapus komentar pada kartu"
		default:
			return models.ActionType("comment_updated"), "memperbarui komentar pada kartu"
		}
	default: // card
		switch op.OperationType {
		case models.OpCreate:
			return models.ActionCardCreated, "membuat kartu"
		case models.OpDelete:
			return models.ActionCardDeleted, "menghapus kartu"
		default:
			return models.ActionCardUpdated, "memperbarui kartu"
		}
	}
}

func syncEntityDisplayName(op models.SyncOperationDTO, result models.SyncOperationResult) string {
	if result.ServerRecord != nil {
		if title, ok := result.ServerRecord["title"].(string); ok && title != "" {
			return `"` + title + `"`
		}
	}
	if title, ok := op.Payload["title"].(string); ok && title != "" {
		return `"` + title + `"`
	}
	return ""
}

// ---------------------------------------------------------------------------
// PULL
// ---------------------------------------------------------------------------

func (s *syncService) PullChanges(ctx context.Context, userPublicID string, cursor string, boardIDFilter string, limit int) (*models.SyncPullResponse, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	sinceTime, sinceID, err := DecodeSyncCursor(cursor)
	if err != nil {
		return nil, fmt.Errorf("invalid sync cursor: %w", err)
	}

	db := config.DB.WithContext(ctx)
	user, err := s.loadUser(db, userPublicID)
	if err != nil {
		return nil, fmt.Errorf("user tidak ditemukan: %w", err)
	}

	// Board yang boleh diakses user (owner atau member).
	var boardIDs []string
	{
		var rows []struct {
			PublicID string `gorm:"column:public_id"`
		}
		q := db.Table("boards").
			Select("public_id").
			Where("owner_public_id = ? OR internal_id IN (SELECT board_internal_id FROM board_members WHERE user_internal_id = ?)",
				user.PublicID, user.InternalID)
		if boardIDFilter != "" {
			q = q.Where("public_id = ?", boardIDFilter)
		}
		if err := q.Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			boardIDs = append(boardIDs, r.PublicID)
		}
	}
	if boardIDFilter != "" && len(boardIDs) == 0 {
		return nil, errors.New("forbidden: no access to board")
	}

	resp := &models.SyncPullResponse{
		ServerTime: time.Now().UTC(),
		Cursor:     cursor,
		Boards:     []map[string]any{},
		Lists:      []map[string]any{},
		Cards:      []map[string]any{},
		Comments:   []map[string]any{},
		Activities: []map[string]any{},
		Tombstones: []models.SyncTombstone{},
	}
	if len(boardIDs) == 0 {
		resp.NextCursor = cursor
		return resp, nil
	}

	maxTime := sinceTime
	maxID := sinceID
	hasMore := false

	// Kondisi cursor komposit (updated_at, internal_id) — template v2.
	cursorWhere := func(colTime, colID string) (string, []any) {
		return fmt.Sprintf("(%s > ?) OR (%s = ? AND %s > ?)", colTime, colTime, colID),
			[]any{sinceTime, sinceTime, sinceID}
	}

	track := func(row map[string]any) {
		if t, ok := row["updated_at"].(time.Time); ok {
			rid := toInt64Val(row["internal_id"])
			if t.After(maxTime) || (t.Equal(maxTime) && rid > maxID) {
				maxTime = t
				maxID = rid
			}
		}
	}

	// Boards
	{
		var rows []map[string]any
		where, args := cursorWhere("updated_at", "internal_id")
		err := db.Table("boards").
			Where("public_id IN ?", boardIDs).
			Where(where, args...).
			Order("updated_at ASC, internal_id ASC").Limit(limit + 1).Find(&rows).Error
		if err != nil {
			return nil, err
		}
		if len(rows) > limit {
			hasMore = true
			rows = rows[:limit]
		}
		for _, r := range rows {
			norm := normalizeSyncRow(r)
			track(norm)
			if isDeletedRow(norm) {
				resp.Tombstones = append(resp.Tombstones, models.SyncTombstone{
					EntityType:    models.EntityBoard,
					PublicID:      stringVal(norm["public_id"]),
					BoardPublicID: stringVal(norm["public_id"]),
					DeletedAt:     deletedAtVal(norm),
				})
			} else {
				resp.Boards = append(resp.Boards, norm)
			}
		}
	}

	// Lists
	{
		var rows []map[string]any
		where, args := cursorWhere("updated_at", "internal_id")
		err := db.Table("lists").
			Where("board_public_id IN ?", boardIDs).
			Where(where, args...).
			Order("updated_at ASC, internal_id ASC").Limit(limit + 1).Find(&rows).Error
		if err != nil {
			return nil, err
		}
		if len(rows) > limit {
			hasMore = true
			rows = rows[:limit]
		}
		for _, r := range rows {
			norm := normalizeSyncRow(r)
			track(norm)
			if isDeletedRow(norm) {
				resp.Tombstones = append(resp.Tombstones, models.SyncTombstone{
					EntityType:    models.EntityList,
					PublicID:      stringVal(norm["public_id"]),
					BoardPublicID: stringVal(norm["board_public_id"]),
					DeletedAt:     deletedAtVal(norm),
				})
			} else {
				resp.Lists = append(resp.Lists, norm)
			}
		}
	}

	// Cards, digabung ke list untuk mengetahui list_public_id
	// dan board_public_id pemiliknya.
	{
		var rows []map[string]any
		where, args := cursorWhere("cards.updated_at", "cards.internal_id")
		err := db.Table("cards").
			Select("cards.*, lists.public_id AS list_public_id, lists.board_public_id AS board_public_id").
			Joins("JOIN lists ON lists.internal_id = cards.list_internal_id").
			Where("lists.board_public_id IN ?", boardIDs).
			Where(where, args...).
			Order("cards.updated_at ASC, cards.internal_id ASC").Limit(limit + 1).Find(&rows).Error
		if err != nil {
			return nil, err
		}
		if len(rows) > limit {
			hasMore = true
			rows = rows[:limit]
		}
		for _, r := range rows {
			norm := normalizeSyncRow(r)
			norm["list_id"] = norm["list_public_id"]
			track(norm)
			if isDeletedRow(norm) {
				resp.Tombstones = append(resp.Tombstones, models.SyncTombstone{
					EntityType:    models.EntityCard,
					PublicID:      stringVal(norm["public_id"]),
					BoardPublicID: stringVal(norm["board_public_id"]),
					DeletedAt:     deletedAtVal(norm),
				})
			} else {
				resp.Cards = append(resp.Cards, norm)
			}
		}
	}

	// Comments, digabung ke card + list untuk mengetahui card_public_id
	// dan board_public_id pemiliknya.
	{
		var rows []map[string]any
		where, args := cursorWhere("comments.updated_at", "comments.internal_id")
		err := db.Table("comments").
			Select("comments.*, cards.public_id AS card_public_id, lists.board_public_id AS board_public_id, users.public_id AS user_public_id").
			Joins("JOIN cards ON cards.internal_id = comments.card_internal_id").
			Joins("JOIN lists ON lists.internal_id = cards.list_internal_id").
			Joins("JOIN users ON users.internal_id = comments.user_internal_id").
			Where("lists.board_public_id IN ?", boardIDs).
			Where(where, args...).
			Order("comments.updated_at ASC, comments.internal_id ASC").Limit(limit + 1).Find(&rows).Error
		if err != nil {
			return nil, err
		}
		if len(rows) > limit {
			hasMore = true
			rows = rows[:limit]
		}
		for _, r := range rows {
			norm := normalizeSyncRow(r)
			track(norm)
			if isDeletedRow(norm) {
				resp.Tombstones = append(resp.Tombstones, models.SyncTombstone{
					EntityType:    models.EntityComment,
					PublicID:      stringVal(norm["public_id"]),
					BoardPublicID: stringVal(norm["board_public_id"]),
					DeletedAt:     deletedAtVal(norm),
				})
			} else {
				resp.Comments = append(resp.Comments, norm)
			}
		}
	}

	// Aktivitas resmi Team Activity Feed sejak cursor (berbasis created_at,
	// tie-break internal_id mengikuti cursor komposit yang sama).
	{
		type actRow struct {
			PublicID          string    `gorm:"column:public_id"`
			BoardPublicID     string    `gorm:"column:board_public_id"`
			UserPublicID      string    `gorm:"column:user_public_id"`
			UserName          string    `gorm:"column:user_name"`
			ActionType        string    `gorm:"column:action_type"`
			Description       string    `gorm:"column:description"`
			ClientOperationID *string   `gorm:"column:client_operation_id"`
			CreatedAt         time.Time `gorm:"column:created_at"`
		}
		var rows []actRow
		err := db.Table("project_activity_logs").
			Select("project_activity_logs.public_id, project_activity_logs.board_public_id, "+
				"project_activity_logs.user_public_id, users.name AS user_name, "+
				"project_activity_logs.action_type, project_activity_logs.description, "+
				"project_activity_logs.client_operation_id, "+
				"project_activity_logs.created_at").
			Joins("JOIN users ON users.internal_id = project_activity_logs.user_internal_id").
			Where("project_activity_logs.board_public_id IN ?", boardIDs).
			Where("project_activity_logs.created_at > ?", sinceTime).
			Order("project_activity_logs.created_at ASC").Limit(limit).Find(&rows).Error
		if err == nil {
			for _, r := range rows {
				item := map[string]any{
					"id":                r.PublicID,
					"board_public_id":   r.BoardPublicID,
					"project_id":        r.BoardPublicID,
					"actor_id":          r.UserPublicID,
					"actor_name":        r.UserName,
					"action":            r.ActionType,
					"summary":           r.Description,
					"description":       r.Description,
					"created_at":        r.CreatedAt,
				}
				if r.ClientOperationID != nil {
					item["client_operation_id"] = *r.ClientOperationID
				}
				resp.Activities = append(resp.Activities, item)
			}
		}
	}

	resp.HasMore = hasMore
	if !maxTime.IsZero() && (maxTime.After(sinceTime) || maxID != sinceID) {
		resp.NextCursor = EncodeSyncCursor(maxTime, maxID)
	} else {
		resp.NextCursor = cursor
	}
	return resp, nil
}

// ---------------------------------------------------------------------------
// STATUS & HEALTH
// ---------------------------------------------------------------------------

func (s *syncService) GetSyncStatus(ctx context.Context) (*models.SyncStatusResponse, error) {
	now := time.Now().UTC()
	return &models.SyncStatusResponse{
		Status:       "ok",
		ServerTime:   now,
		LatestCursor: EncodeSyncCursor(now, 0),
	}, nil
}

func (s *syncService) HealthOK(ctx context.Context) bool {
	sqlDB, err := config.DB.DB()
	if err != nil {
		return false
	}
	return sqlDB.PingContext(ctx) == nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// EncodeSyncCursor mengkodekan cursor komposit (updated_at, internal_id)
// agar record dengan timestamp sama tidak pernah terlewat (template v2).
func EncodeSyncCursor(ts time.Time, internalID int64) string {
	raw := fmt.Sprintf("%d|%d", ts.UTC().UnixNano(), internalID)
	return base64.URLEncoding.EncodeToString([]byte(raw))
}

// DecodeSyncCursor membalik EncodeSyncCursor; cursor kosong mulai dari epoch.
func DecodeSyncCursor(cursor string) (time.Time, int64, error) {
	if strings.TrimSpace(cursor) == "" {
		return time.Unix(0, 0).UTC(), 0, nil
	}
	decoded, err := base64.URLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, 0, err
	}
	parts := strings.SplitN(string(decoded), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, 0, errors.New("malformed cursor")
	}
	nanos, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Time{}, 0, err
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return time.Time{}, 0, err
	}
	return time.Unix(0, nanos).UTC(), id, nil
}

func syncErrorResult(op models.SyncOperationDTO, code, msg string) models.SyncOperationResult {
	return models.SyncOperationResult{
		OperationID:   op.OperationID,
		Status:        models.ResultError,
		EntityType:    op.EntityType,
		EntityLocalID: op.EntityLocalID,
		ErrorCode:     code,
		ErrorMessage:  msg,
	}
}

func copySyncMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func toInt64Val(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case int32:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}

func stringVal(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case []byte:
		return string(s)
	case [16]byte:
		return uuid.UUID(s).String()
	default:
		if v == nil {
			return ""
		}
		return fmt.Sprint(v)
	}
}

func syncValuesEqual(a, b any) bool {
	ab, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return string(ab) == string(bb)
}

func isDeletedRow(row map[string]any) bool {
	v, ok := row["deleted_at"]
	return ok && v != nil
}

func deletedAtVal(row map[string]any) time.Time {
	if t, ok := row["deleted_at"].(time.Time); ok {
		return t
	}
	return time.Time{}
}

// normalizeSyncRow menyamakan tipe nilai hasil scan map GORM/pgx:
// UUID [16]byte -> string, []byte -> string (atau objek JSON bila valid),
// dan menambahkan alias "id" untuk public_id agar klien mudah membacanya.
func normalizeSyncRow(row map[string]any) map[string]any {
	out := make(map[string]any, len(row)+1)
	for k, v := range row {
		switch val := v.(type) {
		case [16]byte:
			out[k] = uuid.UUID(val).String()
		case []byte:
			var parsed any
			if err := json.Unmarshal(val, &parsed); err == nil {
				out[k] = parsed
			} else {
				out[k] = string(val)
			}
		default:
			out[k] = v
		}
	}
	if pub, ok := out["public_id"]; ok {
		out["id"] = pub
	}
	return out
}
