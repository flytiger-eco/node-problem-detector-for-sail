{{/*
Expand the name of the chart.
*/}}
{{- define "node-problem-detector-for-sail.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
We truncate at 63 chars because some Kubernetes name fields are limited to this (by the DNS naming spec).
If release name contains chart name it will be used as a full name.
*/}}
{{- define "node-problem-detector-for-sail.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "node-problem-detector-for-sail.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "node-problem-detector-for-sail.labels" -}}
helm.sh/chart: {{ include "node-problem-detector-for-sail.chart" . }}
{{ include "node-problem-detector-for-sail.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/*
Selector labels
*/}}
{{- define "node-problem-detector-for-sail.selectorLabels" -}}
app.kubernetes.io/name: {{ include "node-problem-detector-for-sail.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Create the name of the service account to use
*/}}
{{- define "node-problem-detector-for-sail.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "node-problem-detector-for-sail.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
Stack-level node placement contract.

An umbrella chart may set global.nodeSelector (map) and
global.nodeAffinity.matchExpressions (list); Helm propagates them to every
subchart as .Values.global. Final placement = global ∧ local: globals merge
in and local values win key conflicts. ignoreGlobalNodePlacement=true opts the
component out of the globals entirely.
*/}}

{{- define "node-problem-detector-for-sail.stackNodeSelector" -}}
{{- $local := .Values.nodeSelector | default dict -}}
{{- $global := dict -}}
{{- if and (not .Values.ignoreGlobalNodePlacement) .Values.global -}}
{{- $global = .Values.global.nodeSelector | default dict -}}
{{- end -}}
{{- $merged := mergeOverwrite (deepCopy $global) $local -}}
{{- if $merged }}{{ toYaml $merged }}{{ end -}}
{{- end -}}

{{/*
stackAffinity renders the complete pod affinity value: the chart's local
`affinity` knob with any global matchExpressions appended into every rendered
nodeSelectorTerm. When no local terms exist and globals provide expressions,
a single term is created from them.
*/}}
{{- define "node-problem-detector-for-sail.stackAffinity" -}}
{{- $exprs := list -}}
{{- if and (not .Values.ignoreGlobalNodePlacement) .Values.global .Values.global.nodeAffinity -}}
{{- $exprs = .Values.global.nodeAffinity.matchExpressions | default list -}}
{{- end -}}
{{- $local := .Values.affinity | default dict | deepCopy -}}
{{- if $exprs -}}
{{- $terms := dig "nodeAffinity" "requiredDuringSchedulingIgnoredDuringExecution" "nodeSelectorTerms" list $local -}}
{{- if $terms -}}
{{- range $term := $terms -}}
{{- $_ := set $term "matchExpressions" (concat ($term.matchExpressions | default list) $exprs) -}}
{{- end -}}
{{- else -}}
{{- $local = dict "nodeAffinity" (dict "requiredDuringSchedulingIgnoredDuringExecution" (dict "nodeSelectorTerms" (list (dict "matchExpressions" $exprs)))) -}}
{{- end -}}
{{- end -}}
{{- if $local }}{{ toYaml $local }}{{ end -}}
{{- end -}}
