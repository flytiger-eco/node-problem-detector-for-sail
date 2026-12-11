/*
 * Copyright 2025 flytiger
 * SPDX-License-Identifier: Apache-2.0
 */

#include "hgmlc.h"

#include <dlfcn.h>
#include <stdlib.h>

typedef hgmlReturn_t (*fn_init_v2)(void);
typedef hgmlReturn_t (*fn_shutdown)(void);
typedef hgmlReturn_t (*fn_get_count_v2)(unsigned int*);
typedef hgmlReturn_t (*fn_get_handle_by_index_v2)(unsigned int, hgmlDevice_t*);
typedef hgmlReturn_t (*fn_get_handle_by_pci)(const char*, hgmlDevice_t*);
typedef hgmlReturn_t (*fn_get_index)(hgmlDevice_t, unsigned int*);
typedef hgmlReturn_t (*fn_get_uuid)(hgmlDevice_t, char*, unsigned int);
typedef hgmlReturn_t (*fn_get_name)(hgmlDevice_t, char*, unsigned int);
typedef hgmlReturn_t (*fn_get_max_mig_count)(hgmlDevice_t, unsigned int*);
typedef hgmlReturn_t (*fn_get_mig_handle_by_index)(hgmlDevice_t, unsigned int, hgmlDevice_t*);
typedef hgmlReturn_t (*fn_get_gpu_instance_id)(hgmlDevice_t, unsigned int*);
typedef hgmlReturn_t (*fn_get_compute_instance_id)(hgmlDevice_t, unsigned int*);
typedef hgmlReturn_t (*fn_get_temperature)(hgmlDevice_t, int, unsigned int*);
typedef hgmlReturn_t (*fn_get_ecc_mode)(hgmlDevice_t, unsigned int*, unsigned int*);
typedef hgmlReturn_t (*fn_get_memory_error_counter)(hgmlDevice_t, int, int, int, unsigned long long*);
typedef hgmlReturn_t (*fn_get_total_ecc_errors)(hgmlDevice_t, int, int, unsigned long long*);
typedef hgmlReturn_t (*fn_get_retired_pages_pending)(hgmlDevice_t, unsigned int*);
typedef hgmlReturn_t (*fn_get_remapped_rows)(hgmlDevice_t, int*, int*, unsigned int*, unsigned int*);
typedef hgmlReturn_t (*fn_get_clocks_event_reasons)(hgmlDevice_t, unsigned long long*);
typedef hgmlReturn_t (*fn_get_max_pcie_width)(hgmlDevice_t, unsigned int*);
typedef hgmlReturn_t (*fn_get_curr_pcie_width)(hgmlDevice_t, unsigned int*);
typedef hgmlReturn_t (*fn_get_fabric_info_v)(hgmlDevice_t, hgmlGpuFabricInfoC_t*);
typedef hgmlReturn_t (*fn_get_icn_link_state)(hgmlDevice_t, unsigned int, unsigned int*);
typedef hgmlReturn_t (*fn_get_field_values)(hgmlDevice_t, int, hgmlFieldValueC_t*);
typedef hgmlReturn_t (*fn_get_driver_version)(char*, unsigned int);
typedef const char* (*fn_error_string)(hgmlReturn_t);
typedef hgmlReturn_t (*fn_validate_inforom)(hgmlDevice_t);

static void* hgml_lib = NULL;

/* Handles of pre-loaded dependency libraries, kept open for the process
 * lifetime so the symbols stay globally resolvable for libhgml.so. */
#define HGML_MAX_DEPS 8
static void* hgml_dep_libs[HGML_MAX_DEPS];
static int hgml_dep_count = 0;
static fn_init_v2 p_init;
static fn_shutdown p_shutdown;
static fn_get_count_v2 p_get_count;
static fn_get_handle_by_index_v2 p_get_handle;
static fn_get_handle_by_pci p_get_handle_pci;
static fn_get_index p_get_index;
static fn_get_uuid p_get_uuid;
static fn_get_name p_get_name;
static fn_get_max_mig_count p_max_mig;
static fn_get_mig_handle_by_index p_mig_handle;
static fn_get_gpu_instance_id p_gpu_inst;
static fn_get_compute_instance_id p_compute_inst;
static fn_get_temperature p_get_temp;
static fn_get_ecc_mode p_get_ecc_mode;
static fn_get_memory_error_counter p_get_mem_err;
static fn_get_total_ecc_errors p_get_total_ecc;
static fn_get_retired_pages_pending p_get_retired_pending;
static fn_get_remapped_rows p_get_remapped;
static fn_get_clocks_event_reasons p_get_clk_reasons;
static fn_get_max_pcie_width p_get_max_pcie;
static fn_get_curr_pcie_width p_get_curr_pcie;
static fn_get_fabric_info_v p_get_fabric;
static fn_get_icn_link_state p_get_icn_state;
static fn_get_field_values p_get_fields;
static fn_get_driver_version p_get_drv_ver;
static fn_error_string p_error_string;
static fn_validate_inforom p_validate_inforom;

static int hgml_sym_missing = 0;

int hgml_load(const char* path) {
	if (hgml_lib != NULL) {
		return 1;
	}
	hgml_lib = dlopen(path, RTLD_NOW | RTLD_GLOBAL);
	if (hgml_lib == NULL) {
		return 0;
	}
	hgml_sym_missing = 0;
	void** slots[] = {
		(void**)&p_init, (void**)&p_shutdown, (void**)&p_get_count, (void**)&p_get_handle,
		(void**)&p_get_handle_pci, (void**)&p_get_index, (void**)&p_get_uuid, (void**)&p_get_name,
		(void**)&p_max_mig, (void**)&p_mig_handle, (void**)&p_gpu_inst, (void**)&p_compute_inst,
		(void**)&p_get_temp, (void**)&p_get_ecc_mode, (void**)&p_get_mem_err, (void**)&p_get_total_ecc,
		(void**)&p_get_retired_pending, (void**)&p_get_remapped, (void**)&p_get_clk_reasons,
		(void**)&p_get_max_pcie, (void**)&p_get_curr_pcie, (void**)&p_get_fabric, (void**)&p_get_icn_state,
		(void**)&p_get_fields, (void**)&p_get_drv_ver, (void**)&p_error_string,
		(void**)&p_validate_inforom,
	};
	const char* names[] = {
		"hgmlInit_v2", "hgmlShutdown", "hgmlDeviceGetCount_v2", "hgmlDeviceGetHandleByIndex_v2",
		"hgmlDeviceGetHandleByPciBusId", "hgmlDeviceGetIndex", "hgmlDeviceGetUUID", "hgmlDeviceGetName",
		"hgmlDeviceGetMaxMigDeviceCount", "hgmlDeviceGetMigDeviceHandleByIndex", "hgmlDeviceGetGpuInstanceId",
		"hgmlDeviceGetComputeInstanceId", "hgmlDeviceGetTemperature", "hgmlDeviceGetEccMode",
		"hgmlDeviceGetMemoryErrorCounter", "hgmlDeviceGetTotalEccErrors", "hgmlDeviceGetRetiredPagesPendingStatus",
		"hgmlDeviceGetRemappedRows", "hgmlDeviceGetCurrentClocksEventReasons", "hgmlDeviceGetMaxPcieLinkWidth",
		"hgmlDeviceGetCurrPcieLinkWidth", "hgmlDeviceGetGpuFabricInfoV", "hgmlDeviceGetIcnLinkState",
		"hgmlDeviceGetFieldValues", "hgmlSystemGetDriverVersion", "hgmlErrorString",
		"hgmlDeviceValidateInforom",
	};
	for (unsigned long i = 0; i < sizeof(slots)/sizeof(slots[0]); i++) {
		*slots[i] = dlsym(hgml_lib, names[i]);
		if (*slots[i] == NULL) {
			hgml_sym_missing++;
		}
	}
	if (hgml_sym_missing) {
	// Fail hard and clean up when symbols are missing: dlclose has unmapped the
	// code pages, so all function pointers must be reset together; otherwise the
	// null-guards would call unmapped memory via dangling non-NULL pointers (SIGSEGV).
		dlclose(hgml_lib);
		hgml_lib = NULL;
		for (unsigned long i = 0; i < sizeof(slots)/sizeof(slots[0]); i++) {
			*slots[i] = NULL;
		}
		return 0;
	}
	return 1;
}

int hgml_dep_load(const char* name) {
	if (hgml_dep_count >= HGML_MAX_DEPS) {
		return 0;
	}
	void* h = dlopen(name, RTLD_NOW | RTLD_GLOBAL);
	if (h == NULL) {
		return 0;
	}
	hgml_dep_libs[hgml_dep_count++] = h;
	return 1;
}

const char* hgml_dlerror(void) { return dlerror(); }
int hgml_loaded(void) { return hgml_lib != NULL; }
int hgml_missing_count(void) { return hgml_sym_missing; }

hgmlReturn_t w_init(void) { return p_init ? p_init() : 1; }
hgmlReturn_t w_shutdown(void) { return p_shutdown ? p_shutdown() : 1; }
hgmlReturn_t w_get_count(unsigned int* c) { return p_get_count ? p_get_count(c) : 1; }
hgmlReturn_t w_get_handle(unsigned int i, hgmlDevice_t* d) { return p_get_handle ? p_get_handle(i, d) : 1; }
hgmlReturn_t w_get_handle_pci(const char* p, hgmlDevice_t* d) { return p_get_handle_pci ? p_get_handle_pci(p, d) : 1; }
hgmlReturn_t w_get_index(hgmlDevice_t d, unsigned int* i) { return p_get_index ? p_get_index(d, i) : 1; }
hgmlReturn_t w_get_uuid(hgmlDevice_t d, char* b, unsigned int n) { return p_get_uuid ? p_get_uuid(d, b, n) : 1; }
hgmlReturn_t w_get_name(hgmlDevice_t d, char* b, unsigned int n) { return p_get_name ? p_get_name(d, b, n) : 1; }
hgmlReturn_t w_max_mig(hgmlDevice_t d, unsigned int* c) { return p_max_mig ? p_max_mig(d, c) : 1; }
hgmlReturn_t w_mig_handle(hgmlDevice_t d, unsigned int i, hgmlDevice_t* m) { return p_mig_handle ? p_mig_handle(d, i, m) : 1; }
hgmlReturn_t w_gpu_inst(hgmlDevice_t d, unsigned int* i) { return p_gpu_inst ? p_gpu_inst(d, i) : 1; }
hgmlReturn_t w_compute_inst(hgmlDevice_t d, unsigned int* i) { return p_compute_inst ? p_compute_inst(d, i) : 1; }
hgmlReturn_t w_get_temp(hgmlDevice_t d, int s, unsigned int* t) { return p_get_temp ? p_get_temp(d, s, t) : 1; }
hgmlReturn_t w_get_ecc_mode(hgmlDevice_t d, unsigned int* c, unsigned int* p) { return p_get_ecc_mode ? p_get_ecc_mode(d, c, p) : 1; }
hgmlReturn_t w_get_mem_err(hgmlDevice_t d, int t, int e, int l, unsigned long long* c) { return p_get_mem_err ? p_get_mem_err(d, t, e, l, c) : 1; }
hgmlReturn_t w_get_total_ecc(hgmlDevice_t d, int t, int e, unsigned long long* c) { return p_get_total_ecc ? p_get_total_ecc(d, t, e, c) : 1; }
hgmlReturn_t w_get_retired_pending(hgmlDevice_t d, unsigned int* p) { return p_get_retired_pending ? p_get_retired_pending(d, p) : 1; }
hgmlReturn_t w_get_remapped(hgmlDevice_t d, int* c, int* u, unsigned int* p, unsigned int* f) { return p_get_remapped ? p_get_remapped(d, c, u, p, f) : 1; }
hgmlReturn_t w_get_clk_reasons(hgmlDevice_t d, unsigned long long* r) { return p_get_clk_reasons ? p_get_clk_reasons(d, r) : 1; }
hgmlReturn_t w_get_max_pcie(hgmlDevice_t d, unsigned int* w) { return p_get_max_pcie ? p_get_max_pcie(d, w) : 1; }
hgmlReturn_t w_get_curr_pcie(hgmlDevice_t d, unsigned int* w) { return p_get_curr_pcie ? p_get_curr_pcie(d, w) : 1; }
hgmlReturn_t w_get_fabric(hgmlDevice_t d, hgmlGpuFabricInfoC_t* f) { return p_get_fabric ? p_get_fabric(d, f) : 1; }
hgmlReturn_t w_get_icn_state(hgmlDevice_t d, unsigned int l, unsigned int* s) { return p_get_icn_state ? p_get_icn_state(d, l, s) : 1; }
hgmlReturn_t w_get_fields(hgmlDevice_t d, int n, hgmlFieldValueC_t* v) { return p_get_fields ? p_get_fields(d, n, v) : 1; }
hgmlReturn_t w_get_drv_ver(char* b, unsigned int n) { return p_get_drv_ver ? p_get_drv_ver(b, n) : 1; }
const char* w_error_string(hgmlReturn_t r) { return p_error_string ? p_error_string(r) : "hgml not loaded"; }
hgmlReturn_t w_validate_inforom(hgmlDevice_t d) { return p_validate_inforom ? p_validate_inforom(d) : 1; }
