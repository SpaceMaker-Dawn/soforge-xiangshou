package bootstrap

import (
	"context"
	"os"

	"gorm.io/gorm"

	auditapp "guard-care/internal/modules/audit/application"
	iaminfra "guard-care/internal/modules/iam/infrastructure"
	patientapp "guard-care/internal/modules/patient/application"
	partnerinfra "guard-care/internal/modules/partner/infrastructure"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/id"
)

// patientDataAccessRepo inserts data_access_logs rows (sensitive read/write trail).
type patientDataAccessRepo struct{ DB *gorm.DB }

func (r *patientDataAccessRepo) Insert(ctx context.Context, actorType, actorID, actorName, resource, resourceID, purpose string, fields []string) error {
	fieldsJSON := []byte("[]")
	if len(fields) > 0 {
		b := []byte("[")
		for i, f := range fields {
			if i > 0 {
				b = append(b, ',')
			}
			b = append(b, '"')
			b = append(b, f...)
			b = append(b, '"')
		}
		b = append(b, ']')
		fieldsJSON = b
	}
	return r.DB.WithContext(ctx).Exec(`INSERT INTO data_access_logs
		(id, actor_type, actor_id, actor_name, resource, resource_id, purpose, fields, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?)`,
		id.New(), actorType, actorID, actorName, resource, resourceID, purpose, string(fieldsJSON), clock.NowMillis()).Error
}

// patientDataAccessAdapter binds patientapp.DataAccessRecorder to the repo above.
type patientDataAccessAdapter struct{ repo *patientDataAccessRepo }

func (a *patientDataAccessAdapter) RecordAccess(ctx context.Context, actorType, actorID, actorName, resource, resourceID, purpose string, fields []string) error {
	return a.repo.Insert(ctx, actorType, actorID, actorName, resource, resourceID, purpose, fields)
}

// patientAuditAdapter converts patient-module audit entries into the audit module's entry type.
type patientAuditAdapter struct {
	svc *auditapp.Service
}

func (a *patientAuditAdapter) Record(ctx context.Context, e patientapp.AuditEntry) error {
	return a.svc.Record(ctx, auditapp.Entry{
		Actor: e.Actor, Action: e.Action, Resource: e.Resource, ResourceID: e.ResourceID,
		CountyID: e.CountyID, RequestID: e.RequestID, IP: e.IP, Detail: e.Detail,
	})
}

// hospitalCheckerAdapter adapts the partner hospital repo to the patient module's HospitalChecker.
type hospitalCheckerAdapter struct {
	repo *partnerinfra.HospitalRepo
}

func (a *hospitalCheckerAdapter) HospitalCounty(ctx context.Context, hospitalID string) (string, bool, error) {
	return a.repo.HospitalCountyOf(ctx, hospitalID)
}

// patientSmsAdapter binds patientapp.SmsCodeSender to the IAM SMSService implementation.
type patientSmsAdapter struct {
	svc *iaminfra.SMSService
}

func (a *patientSmsAdapter) SendPatientCode(ctx context.Context, phoneHash, phone, scene string) (string, error) {
	return a.svc.SendPatientCode(ctx, phoneHash, phone, scene)
}

func (a *patientSmsAdapter) VerifyPatientCode(ctx context.Context, phoneHash, scene, code string) bool {
	return a.svc.VerifyPatientCode(ctx, phoneHash, scene, code)
}

func (a *patientSmsAdapter) DevEcho() bool { return a.svc.DevEcho() }

// patientCipherAdapter binds patientapp.Cipher to the IAM PatientCipher (GC_PATIENT_ENC_KEY domain).
type patientCipherAdapter struct {
	cipher *iaminfra.PatientCipher
}

func (a *patientCipherAdapter) Encrypt(plain string) (string, error) { return a.cipher.Encrypt(plain) }
func (a *patientCipherAdapter) Decrypt(enc string) (string, error)   { return a.cipher.Decrypt(enc) }
func (a *patientCipherAdapter) PhoneHashFor(string) string            { return "" }

// patientCipherFromEnv builds the patient-sensitive cipher from GC_PATIENT_ENC_KEY (dev placeholder).
func patientCipherFromEnv() *iaminfra.PatientCipher {
	return iaminfra.NewPatientCipher(os.Getenv("GC_PATIENT_ENC_KEY"))
}

