package domain

import "testing"

func TestMaskAndRelation(t *testing.T) {
	if got := MaskName("李桂兰"); got != "李**" {
		t.Fatalf("MaskName = %q", got)
	}
	if got := MaskIDCard("330825199001012418"); got != "330825********2418" {
		t.Fatalf("MaskIDCard = %q", got)
	}
	if got := RelationText("FATHER", ""); got != "父亲" {
		t.Fatalf("RelationText = %q", got)
	}
	if got := RelationText("FATHER", "老爸"); got != "老爸" {
		t.Fatalf("RelationText(label) = %q", got)
	}
	if code, ok := ParseRelationCode(" spouse_mother "); !ok || code != RelSpouseMother {
		t.Fatalf("ParseRelationCode = %q %v", code, ok)
	}
	if _, ok := ParseRelationCode("NOPE"); ok {
		t.Fatalf("unknown relation must be rejected")
	}
}

func TestOwnerPermissionsAndPackFields(t *testing.T) {
	owner := PermissionsFor(RoleOwner)
	if !owner.CanEdit || !owner.CanManageSharing || !owner.CanDelete || !owner.CanRevealSensitive || !owner.CanUpdateSensitive {
		t.Fatalf("owner perms = %+v", owner)
	}
	member := PermissionsFor(RoleMember)
	if member.CanEdit || member.CanManageSharing || member.CanDelete || member.CanUpdateSensitive || !member.CanRevealSensitive {
		t.Fatalf("member perms = %+v", member)
	}
	pack := SensitivePack{IDCardNo: "330825199001012418", MedicalSummary: "高血压"}
	if fields := pack.FieldNames(); len(fields) != 2 || fields[0] != "idCardNo" || fields[1] != "medicalSummary" {
		t.Fatalf("FieldNames = %v", fields)
	}
}
