package proto

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPermissionsHelperMarshalAndDecode(t *testing.T) {
	omitted, err := json.Marshal(Permissions{LocalNetwork: true, Incoming: true, FullDisk: false})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(omitted), `"helper"`) {
		t.Fatalf("Helper=false marshaled as %s, want helper omitted", omitted)
	}

	present, err := json.Marshal(Permissions{LocalNetwork: true, Incoming: true, FullDisk: false, Helper: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(present), `"helper":true`) {
		t.Fatalf("Helper=true marshaled as %s, want helper:true", present)
	}

	var decoded Permissions
	if err := Decode(omitted, &decoded); err != nil {
		t.Fatalf("Decode(omitted) = %v", err)
	}
	if decoded != (Permissions{LocalNetwork: true, Incoming: true, FullDisk: false}) {
		t.Fatalf("Decode(omitted) = %+v", decoded)
	}

	decoded = Permissions{}
	if err := Decode(present, &decoded); err != nil {
		t.Fatalf("Decode(present) = %v", err)
	}
	if decoded != (Permissions{LocalNetwork: true, Incoming: true, FullDisk: false, Helper: true}) {
		t.Fatalf("Decode(present) = %+v", decoded)
	}

	for _, bad := range []string{
		`{"local_network":true,"incoming":true,"full_disk":false,"helper":false}`,
		`{"local_network":true,"incoming":true,"full_disk":false,"helper":null}`,
		`{"local_network":true,"incoming":true,"full_disk":false,"helper":"true"}`,
	} {
		if err := Decode([]byte(bad), new(Permissions)); err == nil {
			t.Errorf("Decode(%s) succeeded, want error", bad)
		}
	}
	if err := Decode([]byte(`{"local_network":true,"incoming":true,"full_disk":false,"helper":false}`), new(Permissions)); err != errNotTrue {
		t.Errorf("Decode(helper:false) = %v, want %v", err, errNotTrue)
	}

	var info HostInfo
	if err := Decode(example(t, "host-info-answer"), &info); err != nil {
		t.Fatal(err)
	}
	info.Permissions.Helper = true
	encodedInfo, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	var decodedInfo HostInfo
	if err := Decode(encodedInfo, &decodedInfo); err != nil {
		t.Fatalf("Decode(HostInfo with helper) = %v", err)
	}
	if !decodedInfo.Permissions.Helper {
		t.Fatalf("decodedInfo.Permissions.Helper = false, want true")
	}
}
