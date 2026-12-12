{{- define "ns.name" -}}{{ default .Release.Name .Values.name }}{{- end -}}
{{- define "ns.labels" -}}
app.kubernetes.io/name: {{ include "ns.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Values.image.tag | quote }}
app.kubernetes.io/part-of: crevane
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}
{{- define "ns.selector" -}}
app.kubernetes.io/name: {{ include "ns.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}
