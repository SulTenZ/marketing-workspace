package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgconn"
)

type ErrorCode string

const (
	NotFound           ErrorCode = "NOT_FOUND"
	MethodNotAllowed   ErrorCode = "METHOD_NOT_ALLOWED"
	InvalidOrigin      ErrorCode = "INVALID_ORIGIN"
	InvalidJSON        ErrorCode = "INVALID_JSON"
	RequestTooLarge    ErrorCode = "REQUEST_TOO_LARGE"
	UnsupportedMedia   ErrorCode = "UNSUPPORTED_MEDIA_TYPE"
	InternalError      ErrorCode = "INTERNAL_ERROR"
	RequestTimeout     ErrorCode = "REQUEST_TIMEOUT"
	RequestCancelled   ErrorCode = "REQUEST_CANCELLED"
	ServiceUnavailable ErrorCode = "SERVICE_UNAVAILABLE"

	InvalidQuery           ErrorCode = "INVALID_QUERY"
	InvalidCredentials     ErrorCode = "INVALID_CREDENTIALS"
	SessionInvalid         ErrorCode = "SESSION_INVALID"
	InvalidCSRF            ErrorCode = "INVALID_CSRF"
	PasswordChangeRequired ErrorCode = "PASSWORD_CHANGE_REQUIRED"
	Forbidden              ErrorCode = "FORBIDDEN"
	ValidationFailed       ErrorCode = "VALIDATION_FAILED"
	RateLimited            ErrorCode = "RATE_LIMITED"
	VersionConflict        ErrorCode = "VERSION_CONFLICT"
	IdempotencyConflict    ErrorCode = "IDEMPOTENCY_CONFLICT"
	IdentifierTaken        ErrorCode = "IDENTIFIER_TAKEN"
	LastSupervisor         ErrorCode = "LAST_SUPERVISOR"

	ActiveResponsibilities ErrorCode = "ACTIVE_RESPONSIBILITIES"
	InvalidTransition      ErrorCode = "INVALID_TRANSITION"
	ReopenRequired         ErrorCode = "REOPEN_REQUIRED"
	TaskArchived           ErrorCode = "TASK_ARCHIVED"
	EventArchived          ErrorCode = "EVENT_ARCHIVED"
	ChecklistIncomplete    ErrorCode = "CHECKLIST_INCOMPLETE"
	AssigneeInactive       ErrorCode = "ASSIGNEE_INACTIVE"
	ReviewRequired         ErrorCode = "REVIEW_REQUIRED"
	SelfApprovalForbidden  ErrorCode = "SELF_APPROVAL_FORBIDDEN"

	FileRequired           ErrorCode = "FILE_REQUIRED"
	StorageFull            ErrorCode = "STORAGE_FULL"
	FileStorageUnavailable ErrorCode = "FILE_STORAGE_UNAVAILABLE"
	RangeInvalid           ErrorCode = "RANGE_INVALID"
)

// Error membuat kode katalog dapat dikembalikan langsung oleh service.
func (c ErrorCode) Error() string { return string(c) }

// Problem adalah error katalog dengan detail yang aman ditampilkan.
type Problem struct {
	Code       ErrorCode
	Fields     map[string]string
	RetryAfter int    // detik
	Cause      string // hanya untuk log; tidak boleh memuat rahasia
}

func (p *Problem) Error() string { return string(p.Code) }

// Invalid membuat 422 dari pesan per field; nil bila tidak ada masalah.
func Invalid(fields map[string]string) error {
	if len(fields) == 0 {
		return nil
	}
	return &Problem{Code: ValidationFailed, Fields: fields}
}

type ErrorEnvelope struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code      ErrorCode         `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields"`
	RequestID string            `json:"request_id"`
}

func errorInfo(code ErrorCode) (ErrorCode, int, string) {
	switch code {
	case NotFound:
		return code, http.StatusNotFound, "Resource tidak ditemukan."
	case MethodNotAllowed:
		return code, http.StatusMethodNotAllowed, "Metode HTTP tidak diizinkan."
	case InvalidOrigin:
		return code, http.StatusForbidden, "Origin permintaan tidak diizinkan."
	case InvalidJSON:
		return code, http.StatusBadRequest, "Body JSON tidak valid."
	case RequestTooLarge:
		return code, http.StatusRequestEntityTooLarge, "Ukuran permintaan melebihi batas."
	case UnsupportedMedia:
		return code, http.StatusUnsupportedMediaType, "Gunakan Content-Type application/json."
	case InvalidQuery:
		return code, http.StatusBadRequest, "Parameter permintaan tidak valid."
	case InvalidCredentials:
		return code, http.StatusUnauthorized, "Username, email, atau password salah."
	case SessionInvalid:
		return code, http.StatusUnauthorized, "Sesi berakhir. Silakan masuk kembali."
	case InvalidCSRF:
		return code, http.StatusForbidden, "Permintaan tidak dapat diverifikasi. Muat ulang halaman."
	case PasswordChangeRequired:
		return code, http.StatusForbidden, "Ganti password sementara terlebih dahulu."
	case Forbidden:
		return code, http.StatusForbidden, "Anda tidak memiliki izin untuk aksi ini."
	case ValidationFailed:
		return code, http.StatusUnprocessableEntity, "Periksa kembali isian Anda."
	case VersionConflict:
		return code, http.StatusConflict, "Data sudah diubah pengguna lain. Muat ulang lalu coba lagi."
	case IdempotencyConflict:
		return code, http.StatusConflict, "Permintaan ini sudah dipakai untuk aksi yang berbeda."
	case IdentifierTaken:
		return code, http.StatusConflict, "Username atau email sudah dipakai."
	case LastSupervisor:
		return code, http.StatusConflict, "Harus ada minimal satu Supervisor aktif."
	case ActiveResponsibilities:
		return code, http.StatusConflict, "Akun masih memegang tanggung jawab yang belum selesai."
	case InvalidTransition:
		return code, http.StatusConflict, "Aksi ini tidak dapat dilakukan pada status sekarang."
	case ReopenRequired:
		return code, http.StatusConflict, "Tugas sudah selesai. Buka kembali sebelum mengubahnya."
	case TaskArchived:
		return code, http.StatusConflict, "Tugas sudah diarsipkan. Pulihkan sebelum mengubahnya."
	case EventArchived:
		return code, http.StatusConflict, "Event sudah diarsipkan. Pulihkan sebelum mengubahnya."
	case ChecklistIncomplete:
		return code, http.StatusConflict, "Selesaikan semua item checklist terlebih dahulu."
	case AssigneeInactive:
		return code, http.StatusConflict, "Akun penanggung jawabnya sudah nonaktif. Aktifkan akunnya sebelum melanjutkan."
	case ReviewRequired:
		return code, http.StatusConflict, "Konten dan flyer dari Staff harus disetujui Supervisor."
	case SelfApprovalForbidden:
		return code, http.StatusForbidden, "Anda tidak dapat menyetujui pekerjaan sendiri."
	case FileRequired:
		return code, http.StatusConflict, "Unggah file hasil kerja sebelum meminta review."
	case StorageFull:
		return code, http.StatusConflict, "Ruang penyimpanan file hampir habis. Hubungi Supervisor."
	case FileStorageUnavailable:
		return code, http.StatusServiceUnavailable, "Penyimpanan file sedang tidak tersedia. Coba lagi nanti."
	case RangeInvalid:
		return code, http.StatusRequestedRangeNotSatisfiable, "Bagian file yang diminta tidak tersedia."
	case RateLimited:
		return code, http.StatusTooManyRequests, "Terlalu banyak percobaan. Coba lagi nanti."
	case RequestTimeout:
		return code, http.StatusServiceUnavailable, "Waktu pemrosesan permintaan habis."
	case RequestCancelled:
		return code, http.StatusServiceUnavailable, "Permintaan dibatalkan."
	case ServiceUnavailable:
		return code, http.StatusServiceUnavailable, "Layanan belum tersedia."
	default:
		return InternalError, http.StatusInternalServerError, "Terjadi kesalahan internal."
	}
}

func errorBody(r *http.Request, code ErrorCode, fields map[string]string) []byte {
	if fields == nil {
		fields = map[string]string{}
	}
	code, _, message := errorInfo(code)
	// Hanya katalog tetap; arbitrary error/panic/config tidak keluar ke klien.
	body, _ := json.Marshal(ErrorEnvelope{Error: ErrorDetail{
		Code: code, Message: message, Fields: fields, RequestID: RequestID(r),
	}})
	return append(body, '\n')
}

func WriteError(w http.ResponseWriter, r *http.Request, code ErrorCode) {
	writeProblem(w, r, &Problem{Code: code})
}

// Fail memetakan error service ke respons. Error di luar katalog menjadi 500/503
// tanpa detail; penyebab teknis yang aman hanya masuk access log.
func Fail(w http.ResponseWriter, r *http.Request, err error) {
	var problem *Problem
	var code ErrorCode
	var pg *pgconn.PgError
	var connect *pgconn.ConnectError
	switch {
	case errors.As(err, &problem):
		if problem.Cause != "" {
			noteCause(r.Context(), problem.Cause)
		}
	case errors.As(err, &code):
		problem = &Problem{Code: code}
	case errors.As(err, &pg):
		// NUL valid pada JSON tetapi tidak dapat disimpan PostgreSQL.
		if pg.Code == "22021" || pg.Code == "22P05" {
			problem = &Problem{Code: InvalidJSON}
			break
		}
		noteCause(r.Context(), "SQLSTATE_"+pg.Code)
		problem = &Problem{Code: InternalError}
	case errors.As(err, &connect):
		noteCause(r.Context(), "DATABASE_UNREACHABLE")
		problem = &Problem{Code: ServiceUnavailable}
	default:
		noteCause(r.Context(), fmt.Sprintf("%T", err))
		problem = &Problem{Code: InternalError}
	}
	writeProblem(w, r, problem)
}

// WriteData mengirim envelope {"data": ...}.
func WriteData(w http.ResponseWriter, status int, data any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func writeProblem(w http.ResponseWriter, r *http.Request, problem *Problem) {
	code := problem.Code
	if problem.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(problem.RetryAfter))
	}
	_, status, _ := errorInfo(code)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(errorBody(r, code, problem.Fields))
}
