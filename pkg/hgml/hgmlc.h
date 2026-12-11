/*
 * Copyright 2025 flytiger
 * SPDX-License-Identifier: Apache-2.0
 */

#ifndef HGMLC_H
#define HGMLC_H

typedef int hgmlReturn_t;
typedef struct hgmlDevice_st* hgmlDevice_t;

typedef struct {
	unsigned int fieldId;
	unsigned int scopeId;
	long long timestamp;
	long long latencyUsec;
	unsigned int valueType;
	unsigned int ret;
	unsigned char value[8];
} hgmlFieldValueC_t;

typedef struct {
	unsigned int version;
	unsigned char clusterUuid[16];
	hgmlReturn_t status;
	unsigned int cliqueId;
	unsigned char state;
	unsigned int healthMask;
	unsigned char healthSummary;
} hgmlGpuFabricInfoC_t;

int hgml_load(const char* path);
/* hgml_dep_load pre-loads a private dependency library (e.g. libuki.so) by its
 * bare soname, resolved exactly the way libhgml.so resolves it internally at
 * hgmlInit time (LD_LIBRARY_PATH + loader defaults). The handle is kept open for
 * the process lifetime (single-instance, never-unload design). Returns 1 on
 * success, 0 on failure (diagnose via hgml_dlerror). This pre-check exists
 * because libhgml.so does not fail cleanly when its dependency is missing: it
 * dereferences a null pointer and crashes the whole process (SIGSEGV). */
int hgml_dep_load(const char* name);
const char* hgml_dlerror(void);
int hgml_loaded(void);
int hgml_missing_count(void);

hgmlReturn_t w_init(void);
hgmlReturn_t w_shutdown(void);
hgmlReturn_t w_get_count(unsigned int* c);
hgmlReturn_t w_get_handle(unsigned int i, hgmlDevice_t* d);
hgmlReturn_t w_get_handle_pci(const char* p, hgmlDevice_t* d);
hgmlReturn_t w_get_index(hgmlDevice_t d, unsigned int* i);
hgmlReturn_t w_get_uuid(hgmlDevice_t d, char* b, unsigned int n);
hgmlReturn_t w_get_name(hgmlDevice_t d, char* b, unsigned int n);
hgmlReturn_t w_max_mig(hgmlDevice_t d, unsigned int* c);
hgmlReturn_t w_mig_handle(hgmlDevice_t d, unsigned int i, hgmlDevice_t* m);
hgmlReturn_t w_gpu_inst(hgmlDevice_t d, unsigned int* i);
hgmlReturn_t w_compute_inst(hgmlDevice_t d, unsigned int* i);
hgmlReturn_t w_get_temp(hgmlDevice_t d, int s, unsigned int* t);
hgmlReturn_t w_get_ecc_mode(hgmlDevice_t d, unsigned int* c, unsigned int* p);
hgmlReturn_t w_get_mem_err(hgmlDevice_t d, int t, int e, int l, unsigned long long* c);
hgmlReturn_t w_get_total_ecc(hgmlDevice_t d, int t, int e, unsigned long long* c);
hgmlReturn_t w_get_retired_pending(hgmlDevice_t d, unsigned int* p);
hgmlReturn_t w_get_remapped(hgmlDevice_t d, int* c, int* u, unsigned int* p, unsigned int* f);
hgmlReturn_t w_get_clk_reasons(hgmlDevice_t d, unsigned long long* r);
hgmlReturn_t w_get_max_pcie(hgmlDevice_t d, unsigned int* w);
hgmlReturn_t w_get_curr_pcie(hgmlDevice_t d, unsigned int* w);
hgmlReturn_t w_get_fabric(hgmlDevice_t d, hgmlGpuFabricInfoC_t* f);
hgmlReturn_t w_get_icn_state(hgmlDevice_t d, unsigned int l, unsigned int* s);
hgmlReturn_t w_get_fields(hgmlDevice_t d, int n, hgmlFieldValueC_t* v);
hgmlReturn_t w_get_drv_ver(char* b, unsigned int n);
const char* w_error_string(hgmlReturn_t r);
hgmlReturn_t w_validate_inforom(hgmlDevice_t d);

#endif
