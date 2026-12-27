package errs

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
)

// Error codes. Only add; never change the meaning of an existing code.
const (
	CodeOK           = 0
	CodeBadRequest   = 40000
	CodeUnauthorized = 40100
	CodeForbidden    = 40300
	CodeNotFound     = 40400
	CodeConflict     = 40900
	CodeValidation   = 42200
	CodeRateLimited  = 42900
	CodeInternal     = 50000

	CodeInvalidCredentials     = 20001
	CodeCaptchaInvalid         = 20002
	CodeAccountLocked          = 20003
	CodeAccountDisabled        = 20004
	CodeMFACodeInvalid         = 20005
	CodeMFATokenInvalid        = 20006
	CodeRefreshTokenInvalid    = 20007
	CodeSMSCodeInvalid         = 20008
	CodeSMSRateLimited         = 20009
	CodePasswordPolicy         = 20010
	CodePasswordChangeRequired = 20011
	CodeResetTokenInvalid      = 20012

	CodeOrderStateInvalid    = 42001
	CodeOrderNotPayable      = 42002
	CodeOrderQuoteExpired    = 42003
	CodeCaregiverNotEligible = 43001
	CodeDispatchOfferExpired = 43002
	CodeCheckinOutOfGeofence = 43010
	// CodeCheckinGeofenceUnavailable: the service place has no coordinate on record, so the 500m fence
	// cannot be evaluated at all. Kept apart from 43010 on purpose: 43010 says "you are outside", this
	// one says "we could not check" (compliance: never tell a caregiver they are not at the hospital
	// when the master data is simply missing). Registered in 《工程规范与约定》§3.3 and contracts.
	CodeCheckinGeofenceUnavailable = 43011
	CodeCaregiverCredentialIncomplete = 43003
	CodePartnerLicenseIncomplete     = 43004

	CodePaymentChannelDisabled  = 45001
	CodePaymentAmountMismatch   = 45002
	CodePaymentAlreadyPaid      = 45003
	CodePaymentNotFound         = 45004
	CodeRefundExceedsPaid       = 45005
	CodePaymentProviderError    = 45006
	CodePaymentSignatureInvalid = 45007

	CodePriceBookStateInvalid      = 46001
	CodeContractTemplateState      = 46002
	CodeContractTemplateContent    = 46003

	CodeIncidentStateInvalid    = 47001
	CodeSettlementBatchState    = 47002
	CodeEarningNotSettleable    = 47003

	// Patient archive & sharing (docs/工程规范与约定.md §3.3, 2026-12-27).
	CodePatientLimitReached          = 48001 // HTTP 422: creator reached the 10-patient cap
	CodePatientMemberLimitReached    = 48002 // HTTP 422: at most 6 ACTIVE members (OWNER included)
	CodePatientInvitationInvalid     = 48003 // HTTP 404: invalid, expired or used code (no reason split)
	CodePatientHasActiveOrder        = 48004 // HTTP 409: patient has an in-flight order
	CodePatientAuthorizationRequired = 48005 // HTTP 422: missing/expired per-order authorization letter
	CodeSharedOrderReadOnly          = 48006 // HTTP 403: shared member may not operate someone else's order
)

type AppError struct {
	Code       int
	HTTPStatus int
	Message    string
	Body       any
}

func (e *AppError) Error() string { return fmt.Sprintf("apperror(%d): %s", e.Code, e.Message) }

func New(code, status int, message string, body any) *AppError {
	return &AppError{Code: code, HTTPStatus: status, Message: message, Body: body}
}

func BadRequest(message string, body any) *AppError {
	return New(CodeBadRequest, http.StatusBadRequest, message, body)
}

func Validation(message string, body any) *AppError {
	return New(CodeValidation, http.StatusUnprocessableEntity, message, body)
}

func Unauthorized(code int, message string) *AppError {
	return New(code, http.StatusUnauthorized, message, nil)
}

func Forbidden(code int, message string) *AppError {
	return New(code, http.StatusForbidden, message, nil)
}

func NotFound(message string) *AppError {
	return New(CodeNotFound, http.StatusNotFound, message, nil)
}

func Conflict(message string) *AppError {
	return New(CodeConflict, http.StatusConflict, message, nil)
}

func TooManyRequests(code int, message string) *AppError {
	return New(code, http.StatusTooManyRequests, message, nil)
}

func Internal(message string) *AppError {
	return New(CodeInternal, http.StatusInternalServerError, message, nil)
}

// IsUniqueViolation reports whether err is a PostgreSQL unique_violation (23505).
func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func As(err error) (*AppError, bool) {
	if err == nil {
		return nil, false
	}
	if e, ok := err.(*AppError); ok {
		return e, true
	}
	return nil, false
}
