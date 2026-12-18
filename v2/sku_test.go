package skewer

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/compute/armcompute/v9"
	"github.com/google/go-cmp/cmp"
)

func Test_SKU_GetVMSize(t *testing.T) {
	cases := map[string]struct {
		sku    SKU
		expect *VMSizeType
		err    string
	}{
		"Flex uses name": {
			sku: SKU{Name: to.Ptr("D2s_Flex"), Size: to.Ptr("Flex")},
			expect: &VMSizeType{
				Family: "D", Cpus: "2", AdditiveFeatures: []rune{'s'},
				Flex: to.Ptr("Flex"), Series: "Ds_Flex",
			},
		},
		"Flex Prime uses name": {
			sku: SKU{Name: to.Ptr("E4s_Flex_Prime"), Size: to.Ptr("Flex")},
			expect: &VMSizeType{
				Family: "E", Cpus: "4", AdditiveFeatures: []rune{'s'},
				Flex: to.Ptr("Flex_Prime"), Series: "Es_Flex_Prime",
			},
		},
		"Flex_Prime size uses name": {
			sku: SKU{Name: to.Ptr("E4s_Flex_Prime"), Size: to.Ptr("Flex_Prime")},
			expect: &VMSizeType{
				Family: "E", Cpus: "4", AdditiveFeatures: []rune{'s'},
				Flex: to.Ptr("Flex_Prime"), Series: "Es_Flex_Prime",
			},
		},
		"non-Flex still uses size": {
			sku: SKU{Name: to.Ptr("E4s_Flex_Prime"), Size: to.Ptr("D2s_v3")},
			expect: &VMSizeType{
				Family: "D", Cpus: "2", AdditiveFeatures: []rune{'s'},
				Version: "v3", Series: "Ds_v3",
			},
		},
		"Flex with missing name fails": {
			sku: SKU{Size: to.Ptr("Flex")},
			err: "could not parse VM size ",
		},
		"Flex with unsupported name fails": {
			sku: SKU{Name: to.Ptr("Experimental_Boost4"), Size: to.Ptr("Flex")},
			err: "could not parse VM size Experimental_Boost4",
		},
		"Flex does not strip arbitrary prefixes": {
			sku: SKU{Name: to.Ptr("Other_D2s_Flex"), Size: to.Ptr("Flex")},
			err: "could not parse VM size Other_D2s_Flex",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			vmSize, err := tc.sku.GetVMSize()
			if tc.err != "" {
				if err == nil || err.Error() != tc.err || vmSize != nil {
					t.Fatalf("expected nil and %q, got %v and %v", tc.err, vmSize, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.expect, vmSize); diff != "" {
				t.Errorf("VM size mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func Test_SKU_GetCapabilityQuantity(t *testing.T) {
	cases := map[string]struct {
		sku        armcompute.ResourceSKU
		capability string
		expect     int64
		err        string
	}{
		"empty capability list should return capability not found": {
			sku:        armcompute.ResourceSKU{},
			capability: "",
			err:        (&ErrCapabilityNotFound{""}).Error(),
		},
		"empty capability should not match sku with empty list of capabilities": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{},
			},
			capability: "",
			err:        (&ErrCapabilityNotFound{""}).Error(),
		},
		"empty capability should fail to parse when not integer": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr(""),
						Value: to.Ptr("False"),
					},
				},
			},
			capability: "",
			err:        "CapabilityValueParse: failed to parse string 'False' as int64, error: 'strconv.ParseInt: parsing \"False\": invalid syntax'", //nolint:lll
		},
		"foo capability should return successfully with integer": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("foo"),
						Value: to.Ptr("100"),
					},
				},
			},
			capability: "foo",
			expect:     100,
		},
		"capability name matching should be case insensitive - lowercase query": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("VCPUs"),
						Value: to.Ptr("8"),
					},
				},
			},
			capability: "vcpus",
			expect:     8,
		},
		"capability name matching should be case insensitive - uppercase query": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("memoryGB"),
						Value: to.Ptr("32"),
					},
				},
			},
			capability: "MEMORYGB",
			expect:     32,
		},
		"capability name matching should be case insensitive - mixed case query": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("maxResourceVolumeMB"),
						Value: to.Ptr("1024"),
					},
				},
			},
			capability: "MaxResourceVolumeMb",
			expect:     1024,
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			sku := SKU(tc.sku)
			quantity, err := sku.GetCapabilityIntegerQuantity(tc.capability)
			if tc.err != "" {
				if err == nil {
					t.Errorf("expected failure with error '%s' but did not occur", tc.err)
				}
				if diff := cmp.Diff(tc.err, err.Error()); diff != "" {
					t.Error(diff)
				}
			} else {
				if err != nil {
					t.Errorf("expected success but failure occurred with error '%s'", err)
				}
				if diff := cmp.Diff(tc.expect, quantity); diff != "" {
					t.Error(diff)
				}
			}
		})
	}
}

func Test_SKU_GetCapabilityFloatQuantity(t *testing.T) {
	cases := map[string]struct {
		sku        armcompute.ResourceSKU
		capability string
		expect     float64
		err        string
	}{
		"empty capability list should return capability not found": {
			sku:        armcompute.ResourceSKU{},
			capability: "",
			err:        (&ErrCapabilityNotFound{""}).Error(),
		},
		"capability should return successfully with float": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("memoryGB"),
						Value: to.Ptr("7.5"),
					},
				},
			},
			capability: "memoryGB",
			expect:     7.5,
		},
		"capability name matching should be case insensitive for float": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("MemoryGB"),
						Value: to.Ptr("16.0"),
					},
				},
			},
			capability: "memorygb",
			expect:     16.0,
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			sku := SKU(tc.sku)
			quantity, err := sku.GetCapabilityFloatQuantity(tc.capability)
			if tc.err != "" {
				if err == nil {
					t.Errorf("expected failure with error '%s' but did not occur", tc.err)
				}
				if diff := cmp.Diff(tc.err, err.Error()); diff != "" {
					t.Error(diff)
				}
			} else {
				if err != nil {
					t.Errorf("expected success but failure occurred with error '%s'", err)
				}
				if diff := cmp.Diff(tc.expect, quantity); diff != "" {
					t.Error(diff)
				}
			}
		})
	}
}

func Test_SKU_GetCapabilityString(t *testing.T) {
	cases := map[string]struct {
		sku        armcompute.ResourceSKU
		capability string
		expect     string
		err        string
	}{
		"empty capability list should return capability not found": {
			sku:        armcompute.ResourceSKU{},
			capability: "",
			err:        (&ErrCapabilityNotFound{""}).Error(),
		},
		"capability should return successfully with string": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("CPUArchitectureType"),
						Value: to.Ptr("x64"),
					},
				},
			},
			capability: "CPUArchitectureType",
			expect:     "x64",
		},
		"capability name matching should be case insensitive for string": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("CPUArchitectureType"),
						Value: to.Ptr("Arm64"),
					},
				},
			},
			capability: "cpuarchitecturetype",
			expect:     "Arm64",
		},
		"capability name matching should be case insensitive - mixed case string": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("hyperVGenerations"),
						Value: to.Ptr("V1,V2"),
					},
				},
			},
			capability: "HyperVGenerations",
			expect:     "V1,V2",
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			sku := SKU(tc.sku)
			result, err := sku.GetCapabilityString(tc.capability)
			if tc.err != "" {
				if err == nil {
					t.Errorf("expected failure with error '%s' but did not occur", tc.err)
				}
				if diff := cmp.Diff(tc.err, err.Error()); diff != "" {
					t.Error(diff)
				}
			} else {
				if err != nil {
					t.Errorf("expected success but failure occurred with error '%s'", err)
				}
				if diff := cmp.Diff(tc.expect, result); diff != "" {
					t.Error(diff)
				}
			}
		})
	}
}

func Test_SKU_GetCapabilityDate(t *testing.T) {
	tests := map[string]struct {
		capabilities []*armcompute.ResourceSKUCapabilities
		capability   string
		want         time.Time
		wantError    error
	}{
		"missing capability": {
			capability: RetirementDateUTC,
			wantError:  &ErrCapabilityNotFound{},
		},
		"nil capability value": {
			capabilities: []*armcompute.ResourceSKUCapabilities{
				{
					Name: to.Ptr(RetirementDateUTC),
				},
			},
			capability: RetirementDateUTC,
			wantError:  &ErrCapabilityValueNil{},
		},
		"invalid capability value": {
			capabilities: []*armcompute.ResourceSKUCapabilities{
				{
					Name:  to.Ptr(RetirementDateUTC),
					Value: to.Ptr("not-a-date"),
				},
			},
			capability: RetirementDateUTC,
			wantError:  &ErrCapabilityValueParse{},
		},
		"valid capability value with case-insensitive name": {
			capabilities: []*armcompute.ResourceSKUCapabilities{
				{
					Name:  to.Ptr("retirementdateutc"),
					Value: to.Ptr("08/31/2023"),
				},
			},
			capability: RetirementDateUTC,
			want:       time.Date(2023, time.August, 31, 0, 0, 0, 0, time.UTC),
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			sku := SKU(armcompute.ResourceSKU{Capabilities: test.capabilities})
			got, err := sku.GetCapabilityDate(test.capability)
			if test.wantError != nil {
				if reflect.TypeOf(err) != reflect.TypeOf(test.wantError) {
					t.Fatalf("expected error %T, got %v", test.wantError, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func Test_SKU_GetRetirementDate(t *testing.T) {
	retirementDate := time.Date(2023, time.August, 31, 0, 0, 0, 0, time.UTC)
	tests := map[string]struct {
		capabilities []*armcompute.ResourceSKUCapabilities
		want         *time.Time
		wantError    bool
	}{
		"missing retirement date returns nil": {},
		"retirement date is returned": {
			capabilities: []*armcompute.ResourceSKUCapabilities{
				{
					Name:  to.Ptr(RetirementDateUTC),
					Value: to.Ptr("08/31/2023"),
				},
			},
			want: &retirementDate,
		},
		"invalid retirement date returns an error": {
			capabilities: []*armcompute.ResourceSKUCapabilities{
				{
					Name:  to.Ptr(RetirementDateUTC),
					Value: to.Ptr("not-a-date"),
				},
			},
			wantError: true,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			sku := SKU(armcompute.ResourceSKU{Capabilities: test.capabilities})
			got, err := sku.GetRetirementDate()
			if test.wantError {
				if err == nil {
					t.Fatal("expected an error")
				}
				if got != nil {
					t.Fatalf("expected a nil retirement date, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func Test_SKU_HasCapability(t *testing.T) {
	cases := map[string]struct {
		sku        armcompute.ResourceSKU
		capability string
		expect     bool
	}{
		"empty capability should not match empty sku": {
			sku:        armcompute.ResourceSKU{},
			capability: "",
		},
		"empty capability should not match sku with empty list of capabilities": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{},
			},
			capability: "",
		},
		"empty capability should not match when present and false": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr(""),
						Value: to.Ptr("False"),
					},
				},
			},
			capability: "",
		},
		"empty capability should not match when present and weird value": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr(""),
						Value: to.Ptr("foobar"),
					},
				},
			},
			capability: "",
		},
		"foo capability should not match when false": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("foo"),
						Value: to.Ptr("False"),
					},
				},
			},
			capability: "foo",
		},
		"foo capability should match when true": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("foo"),
						Value: to.Ptr("True"),
					},
				},
			},
			capability: "foo",
			expect:     true,
		},
		"capability name matching should be case insensitive - uppercase capability": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("EncryptionAtHostSupported"),
						Value: to.Ptr("True"),
					},
				},
			},
			capability: "encryptionathostsupported",
			expect:     true,
		},
		"capability name matching should be case insensitive - mixed case capability": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("acceleratednetworkingenabled"),
						Value: to.Ptr("True"),
					},
				},
			},
			capability: "AcceleratedNetworkingEnabled",
			expect:     true,
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			sku := SKU(tc.sku)
			if diff := cmp.Diff(tc.expect, sku.HasCapability(tc.capability)); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func Test_SKU_HasCapabilityWithMinCapacity(t *testing.T) {
	cases := map[string]struct {
		sku        armcompute.ResourceSKU
		capability string
		capacity   int64
		expect     bool
		err        error
	}{
		"empty capability should not match empty sku": {
			sku:        armcompute.ResourceSKU{},
			capability: "",
		},
		"empty capability should not match sku with empty list of capabilities": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{},
			},
			capability: "",
		},
		"empty capability should error when present and weird value": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr(""),
						Value: to.Ptr("foobar"),
					},
				},
			},
			capability: "",
			err:        fmt.Errorf("failed to parse string 'foobar' as int64: strconv.ParseInt: parsing \"foobar\": invalid syntax"),
		},
		"empty capability should  match when present with zero capacity and requesting zero": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr(""),
						Value: to.Ptr("0"),
					},
				},
			},
			capability: "",
			expect:     true,
		},
		"foo capability should not match when present and less than capacity": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("foo"),
						Value: to.Ptr("100"),
					},
				},
			},
			capability: "foo",
			capacity:   200,
		},
		"foo capability should match when true": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("foo"),
						Value: to.Ptr("10"),
					},
				},
			},
			capability: "foo",
			capacity:   5,
			expect:     true,
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			sku := SKU(tc.sku)
			got, err := sku.HasCapabilityWithMinCapacity(tc.capability, tc.capacity)
			if tc.err != nil {
				if diff := cmp.Diff(tc.err.Error(), err.Error()); diff != "" {
					t.Error(diff)
				}
			} else {
				if diff := cmp.Diff(tc.expect, got); diff != "" {
					t.Error(diff)
				}
			}
		})
	}
}

func Test_SKU_GetResourceTypeAndName(t *testing.T) {
	cases := map[string]struct {
		sku                armcompute.ResourceSKU
		expectName         string
		expectResourceType string
	}{
		"nil resourceType should return empty string": {
			sku:                armcompute.ResourceSKU{},
			expectResourceType: "",
			expectName:         "",
		},
		"empty resourceType should return empty string": {
			sku: armcompute.ResourceSKU{
				Name:         to.Ptr(""),
				ResourceType: to.Ptr(""),
			},
			expectResourceType: "",
			expectName:         "",
		},
		"populated resourceType should return correctly": {
			sku: armcompute.ResourceSKU{
				Name:         to.Ptr("foo"),
				ResourceType: to.Ptr("foo"),
			},
			expectResourceType: "foo",
			expectName:         "foo",
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			sku := SKU(tc.sku)
			if diff := cmp.Diff(tc.expectName, sku.GetName()); diff != "" {
				t.Errorf("mismatched name\n%s", diff)
			}
			if diff := cmp.Diff(tc.expectResourceType, sku.GetResourceType()); diff != "" {
				t.Errorf("mismatched resourceType\n%s", diff)
			}
		})
	}
}

func Test_SKU_IsResourceType(t *testing.T) {
	cases := map[string]struct {
		sku          armcompute.ResourceSKU
		resourceType string
		expect       bool
	}{
		"nil resourceType should not match anything": {
			sku:          armcompute.ResourceSKU{},
			resourceType: "",
		},
		"empty resourceType should match empty string": {
			sku: armcompute.ResourceSKU{
				ResourceType: to.Ptr(""),
			},
			resourceType: "",
			expect:       true,
		},
		"empty resourceType should not match non-empty string": {
			sku: armcompute.ResourceSKU{
				ResourceType: to.Ptr(""),
			},
			resourceType: "foo",
		},
		"populated resourceType should match itself": {
			sku: armcompute.ResourceSKU{
				ResourceType: to.Ptr("foo"),
			},
			resourceType: "foo",
			expect:       true,
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			sku := SKU(tc.sku)
			if diff := cmp.Diff(tc.expect, sku.IsResourceType(tc.resourceType)); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func Test_SKU_GetLocation(t *testing.T) {
	cases := map[string]struct {
		sku       armcompute.ResourceSKU
		expect    string
		expectErr string
	}{
		"nil locations should return empty string": {
			sku:    armcompute.ResourceSKU{},
			expect: "",
		},
		"empty array of locations return empty string": {
			sku: armcompute.ResourceSKU{
				Locations: []*string{},
			},
			expect: "",
		},
		"single empty value should return empty string": {
			sku: armcompute.ResourceSKU{
				Locations: []*string{
					to.Ptr(""),
				},
			},
			expect: "",
		},
		"populated location should return correctly": {
			sku: armcompute.ResourceSKU{
				Locations: []*string{
					to.Ptr("foo"),
				},
			},
			expect: "foo",
		},
		"should return error with multiple choices": {
			sku: armcompute.ResourceSKU{
				Locations: []*string{
					to.Ptr("bar"),
					to.Ptr("foo"),
				},
			},
			expectErr: "sku had multiple locations, refusing to disambiguate",
		},
		"should return error with no choices": {
			sku: armcompute.ResourceSKU{
				Locations: []*string{},
			},
			expectErr: "sku had no locations",
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			sku := SKU(tc.sku)
			got, err := sku.GetLocation()
			if tc.expectErr != "" {
				if err == nil {
					t.Errorf("expected error '%s', but got none", tc.expectErr)
				}
				if err.Error() != tc.expectErr {
					t.Errorf("expected error '%s', but got '%s'", tc.expectErr, err.Error())
				}
			}
			if diff := cmp.Diff(tc.expect, got); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func Test_SKU_AvailabilityZones(t *testing.T) {}

//nolint:funlen
func Test_SKU_HasCapabilityInZone(t *testing.T) {
	cases := map[string]struct {
		sku        armcompute.ResourceSKU
		capability string
		zone       string
		expect     bool
	}{
		"should return false when capability is false": {
			sku: armcompute.ResourceSKU{
				LocationInfo: []*armcompute.ResourceSKULocationInfo{
					{
						ZoneDetails: []*armcompute.ResourceSKUZoneDetails{
							{
								Name: []*string{to.Ptr("1"), to.Ptr("3")},
								Capabilities: []*armcompute.ResourceSKUCapabilities{
									{
										Name:  to.Ptr("foo"),
										Value: to.Ptr("False"),
									},
								},
							},
						},
					},
				},
			},
			capability: "foo",
			zone:       "1",
			expect:     false,
		},
		"should return false when zone doesn't match": {
			sku: armcompute.ResourceSKU{
				LocationInfo: []*armcompute.ResourceSKULocationInfo{
					{
						ZoneDetails: []*armcompute.ResourceSKUZoneDetails{
							{
								Name: []*string{to.Ptr("1"), to.Ptr("3")},
								Capabilities: []*armcompute.ResourceSKUCapabilities{
									{
										Name:  to.Ptr("foo"),
										Value: to.Ptr("True"),
									},
								},
							},
						},
					},
				},
			},
			capability: "foo",
			zone:       "2",
			expect:     false,
		},
		"should not return true when the capability is not set in availability zone but set on sku capability": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr("foo"),
						Value: to.Ptr("True"),
					},
				},
			},
			capability: "foo",
			zone:       "1",
			expect:     false,
		},
		"should return true when capability and zone match": {
			sku: armcompute.ResourceSKU{
				LocationInfo: []*armcompute.ResourceSKULocationInfo{
					{
						ZoneDetails: []*armcompute.ResourceSKUZoneDetails{
							{
								Name: []*string{to.Ptr("1"), to.Ptr("3")},
								Capabilities: []*armcompute.ResourceSKUCapabilities{
									{
										Name:  to.Ptr("foo"),
										Value: to.Ptr("True"),
									},
								},
							},
						},
					},
				},
			},
			capability: "foo",
			zone:       "1",
			expect:     true,
		},
		"should return true when capability and zone match for zone 3": {
			sku: armcompute.ResourceSKU{
				LocationInfo: []*armcompute.ResourceSKULocationInfo{
					{
						ZoneDetails: []*armcompute.ResourceSKUZoneDetails{
							{
								Name: []*string{to.Ptr("1"), to.Ptr("3")},
								Capabilities: []*armcompute.ResourceSKUCapabilities{
									{
										Name:  to.Ptr("foo"),
										Value: to.Ptr("True"),
									},
								},
							},
						},
					},
				},
			},
			capability: "foo",
			zone:       "3",
			expect:     true,
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			sku := SKU(tc.sku)
			if diff := cmp.Diff(tc.expect, sku.HasCapabilityInZone(tc.capability, tc.zone)); diff != "" {
				t.Error(diff)
			}
		})
	}
}

// Test_SKU_MemberOf tests the SKU MemberOf method
func Test_SKU_Includes(t *testing.T) {
	cases := map[string]struct {
		skuList []SKU
		sku     SKU
		expect  bool
	}{
		"empty list should not include": {
			skuList: []SKU{},
			sku: SKU{
				Name: to.Ptr("foo"),
			},
			expect: false,
		},
		"missing name should not include": {
			skuList: []SKU{
				{
					Name: to.Ptr("foo"),
				},
			},
			sku: SKU{
				Name: to.Ptr("bar"),
			},
			expect: false,
		},
		"name is included": {
			skuList: []SKU{
				{
					Name: to.Ptr("foo"),
				},
				{
					Name: to.Ptr("bar"),
				},
			},
			sku: SKU{
				Name: to.Ptr("bar"),
			},
			expect: true,
		},
		"name matching should be case insensitive": {
			skuList: []SKU{
				{
					Name: to.Ptr("Standard_D4s_v3"),
				},
				{
					Name: to.Ptr("Standard_F8s_v2"),
				},
			},
			sku: SKU{
				Name: to.Ptr("standard_d4s_v3"),
			},
			expect: true,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if diff := cmp.Diff(tc.expect, tc.sku.MemberOf(tc.skuList)); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func Test_SKU_IsLowPriorityCapable(t *testing.T) {
	cases := map[string]struct {
		sku    armcompute.ResourceSKU
		expect bool
	}{
		"should return false when no capabilities": {
			sku: armcompute.ResourceSKU{},
		},
		"should return false when capability is False": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr(LowPriorityCapable),
						Value: to.Ptr("False"),
					},
				},
			},
		},
		"should return true when capability is True": {
			sku: armcompute.ResourceSKU{
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{
						Name:  to.Ptr(LowPriorityCapable),
						Value: to.Ptr("True"),
					},
				},
			},
			expect: true,
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			sku := SKU(tc.sku)
			if diff := cmp.Diff(tc.expect, sku.IsLowPriorityCapable()); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func Test_SKU_IsNestedVirtualizationSupported(t *testing.T) {
	cases := map[string]struct {
		sku    armcompute.ResourceSKU
		expect bool
	}{
		"name-based fallback": {
			sku:    armcompute.ResourceSKU{Size: to.Ptr("D2_v3")},
			expect: true,
		},
		"API capability": {
			sku: armcompute.ResourceSKU{
				Size: to.Ptr("D2ds_v7"),
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{Name: to.Ptr(SupportedVirtualizationTypes), Value: to.Ptr(NestedVirtualization)},
				},
			},
			expect: true,
		},
		"unsupported": {
			sku: armcompute.ResourceSKU{Size: to.Ptr("D4ps_v6")},
		},
		"unrelated virtualization type": {
			sku: armcompute.ResourceSKU{
				Size: to.Ptr("D2ds_v7"),
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{Name: to.Ptr(SupportedVirtualizationTypes), Value: to.Ptr("OtherVirtualization")},
				},
			},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			sku := SKU(tc.sku)
			if diff := cmp.Diff(tc.expect, sku.IsNestedVirtualizationSupported()); diff != "" {
				t.Errorf("unexpected support result (-want +got):\n%s", diff)
			}
		})
	}
}

func Test_SKU_IsDirectVirtualizationSupported(t *testing.T) {
	cases := map[string]struct {
		sku    armcompute.ResourceSKU
		expect bool
	}{
		"API capability": {
			sku: armcompute.ResourceSKU{
				Size: to.Ptr("D32pvds_v7"),
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{Name: to.Ptr(SupportedVirtualizationTypes), Value: to.Ptr(DirectVirtualization)},
				},
			},
			expect: true,
		},
		"name-based fallback": {
			sku:    armcompute.ResourceSKU{Size: to.Ptr("NC64as_T4_v3")},
			expect: true,
		},
		"unsupported": {
			sku: armcompute.ResourceSKU{Size: to.Ptr("D4ps_v6")},
		},
		"nested virtualization": {
			sku: armcompute.ResourceSKU{
				Size: to.Ptr("D2ds_v7"),
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{Name: to.Ptr(SupportedVirtualizationTypes), Value: to.Ptr(NestedVirtualization)},
				},
			},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			sku := SKU(tc.sku)
			if diff := cmp.Diff(tc.expect, sku.IsDirectVirtualizationSupported()); diff != "" {
				t.Errorf("unexpected support result (-want +got):\n%s", diff)
			}
		})
	}
}

func Test_SKU_TDXCapabilityOverrides(t *testing.T) {
	features := map[string]struct {
		capability string
		supported  func(*SKU) bool
	}{
		"accelerated networking": {
			capability: AcceleratedNetworking,
			supported:  (*SKU).IsAcceleratedNetworkingSupported,
		},
		"ephemeral OS disk": {
			capability: EphemeralOSDisk,
			supported:  (*SKU).IsEphemeralOSDiskSupported,
		},
	}
	cases := map[string]struct {
		confidentialType string
		capabilityValue  string
		expect           bool
	}{
		"TDX overrides advertised support": {
			confidentialType: ConfidentialComputingTypeTDX,
			capabilityValue:  string(CapabilitySupported),
		},
		"combined SNP and TDX overrides advertised support": {
			confidentialType: ConfidentialComputingTypeSNP + "," + ConfidentialComputingTypeTDX,
			capabilityValue:  string(CapabilitySupported),
		},
		"case insensitive TDX overrides advertised support": {
			confidentialType: "tdx",
			capabilityValue:  string(CapabilitySupported),
		},
		"SNP preserves advertised support": {
			confidentialType: ConfidentialComputingTypeSNP,
			capabilityValue:  string(CapabilitySupported),
			expect:           true,
		},
		"non-confidential SKU preserves advertised support": {
			capabilityValue: string(CapabilitySupported),
			expect:          true,
		},
		"unsupported capability remains unsupported": {
			capabilityValue: string(CapabilityUnsupported),
		},
		"missing capabilities remain unsupported": {},
	}

	for featureName, feature := range features {
		t.Run(featureName, func(t *testing.T) {
			for name, tc := range cases {
				t.Run(name, func(t *testing.T) {
					sku := SKU{}
					if tc.confidentialType != "" {
						sku.Capabilities = append(sku.Capabilities, &armcompute.ResourceSKUCapabilities{
							Name:  to.Ptr(CapabilityConfidentialComputingType),
							Value: to.Ptr(tc.confidentialType),
						})
					}
					if tc.capabilityValue != "" {
						sku.Capabilities = append(sku.Capabilities, &armcompute.ResourceSKUCapabilities{
							Name:  to.Ptr(feature.capability),
							Value: to.Ptr(tc.capabilityValue),
						})
					}
					if diff := cmp.Diff(tc.expect, feature.supported(&sku)); diff != "" {
						t.Errorf("unexpected support result (-want +got):\n%s", diff)
					}
				})
			}
		})
	}
}

func Test_SKU_IsConfidentialComputingTypeSNP(t *testing.T) {
	cases := map[string]struct {
		sku    armcompute.ResourceSKU
		expect bool
	}{
		"API capability": {
			sku: armcompute.ResourceSKU{
				Size: to.Ptr("DC4as_v5"),
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{Name: to.Ptr(CapabilityConfidentialComputingType), Value: to.Ptr(ConfidentialComputingTypeSNP)},
				},
			},
			expect: true,
		},
		"non-confidential SKU": {
			sku: armcompute.ResourceSKU{Size: to.Ptr("D2ds_v7")},
		},
		"confidential child is not SNP host": {
			sku: armcompute.ResourceSKU{Size: to.Ptr("DC4as_cc_v5")},
		},
		"different confidential type": {
			sku: armcompute.ResourceSKU{
				Size: to.Ptr("D2ds_v7"),
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{Name: to.Ptr(CapabilityConfidentialComputingType), Value: to.Ptr(ConfidentialComputingTypeTDX)},
				},
			},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			sku := SKU(tc.sku)
			actual, err := sku.IsConfidentialComputingTypeSNP()
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.expect, actual); diff != "" {
				t.Errorf("unexpected SNP result (-want +got):\n%s", diff)
			}
		})
	}
}

func Test_SKU_IsConfidentialComputingTypeTDX(t *testing.T) {
	cases := map[string]struct {
		sku    armcompute.ResourceSKU
		expect bool
	}{
		"API capability": {
			sku: armcompute.ResourceSKU{
				Size: to.Ptr("DC4es_v5"),
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{Name: to.Ptr(CapabilityConfidentialComputingType), Value: to.Ptr(ConfidentialComputingTypeTDX)},
				},
			},
			expect: true,
		},
		"non-confidential SKU": {
			sku: armcompute.ResourceSKU{Size: to.Ptr("D2ds_v7")},
		},
		"different confidential type": {
			sku: armcompute.ResourceSKU{
				Size: to.Ptr("DC4as_v5"),
				Capabilities: []*armcompute.ResourceSKUCapabilities{
					{Name: to.Ptr(CapabilityConfidentialComputingType), Value: to.Ptr(ConfidentialComputingTypeSNP)},
				},
			},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			sku := SKU(tc.sku)
			actual, err := sku.IsConfidentialComputingTypeTDX()
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.expect, actual); diff != "" {
				t.Errorf("unexpected TDX result (-want +got):\n%s", diff)
			}
		})
	}
}

func Test_SKU_IsNestedSNPSupported(t *testing.T) {
	cases := map[string]struct {
		size   string
		expect bool
	}{
		"DCas confidential child":            {size: "DC4as_cc_v5", expect: true},
		"DCads confidential child":           {size: "DC4ads_cc_v5", expect: true},
		"DCas v6 4-vCPU confidential child":  {size: "DC4as_cc_v6", expect: true},
		"DCas v6 32-vCPU confidential child": {size: "DC32as_cc_v6", expect: true},
		"ECas confidential child":            {size: "EC96as_cc_v5", expect: true},
		"ECads confidential child":           {size: "EC96ads_cc_v5", expect: true},
		"SNP host":                           {size: "DC4as_v5"},
		"non-confidential SKU":               {size: "D2ds_v7"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			sku := SKU(armcompute.ResourceSKU{Size: to.Ptr(tc.size)})
			if diff := cmp.Diff(tc.expect, sku.IsNestedSNPSupported()); diff != "" {
				t.Errorf("unexpected child SNP result (-want +got):\n%s", diff)
			}
		})
	}
}

// Confirms the uppercase Name decoding fix for https://github.com/Azure/azure-sdk-for-go/issues/23342.
func Test_SKU_UnmarshalZoneDetails(t *testing.T) {
	var resource armcompute.ResourceSKU
	err := json.Unmarshal([]byte(`{
		"name": "Standard_D2s_v3",
		"locationInfo": [{
			"location": "eastus2",
			"zoneDetails": [{
				"Name": ["1", "2", "3"],
				"capabilities": [{"name": "UltraSSDAvailable", "value": "True"}]
			}]
		}]
	}`), &resource)
	if err != nil {
		t.Fatal(err)
	}

	sku := SKU(resource)
	for _, zone := range []string{"1", "2", "3"} {
		if !sku.IsUltraSSDAvailableInAvailabilityZone(zone) {
			t.Errorf("expected Ultra SSD availability in zone %s after decoding uppercase Name", zone)
		}
	}
	if sku.IsUltraSSDAvailableInAvailabilityZone("4") {
		t.Error("expected no Ultra SSD availability in zone 4")
	}
}
