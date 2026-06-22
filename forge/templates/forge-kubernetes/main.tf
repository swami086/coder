terraform {
  required_providers {
    coder = {
      source = "coder/coder"
    }
    kubernetes = {
      source = "hashicorp/kubernetes"
    }
  }
}

provider "coder" {}

variable "use_kubeconfig" {
  type        = bool
  description = <<-EOF
  Use host kubeconfig? (true/false)

  Set this to false if the Coder host is itself running as a Pod on the same
  Kubernetes cluster as you are deploying workspaces to.

  Set this to true if the Coder host is running outside the Kubernetes cluster
  for workspaces.  A valid "~/.kube/config" must be present on the Coder host.
  EOF
  default     = false
}

variable "namespace" {
  type        = string
  description = "The Kubernetes namespace to create workspaces in (must exist prior to creating workspaces). If the Coder host is itself running as a Pod on the same Kubernetes cluster as you are deploying workspaces to, set this to the same namespace."
}

# Aibridge URL injected at deploy time; defaults to the in-cluster service address.
variable "aibridge_url" {
  type        = string
  description = "Base URL for the aibridge LLM proxy (e.g. http://aibridge.svc.cluster.local)."
  default     = "http://aibridge.svc.cluster.local"
}

variable "ai_gateway_url" {
  type        = string
  description = "Forge AI Gateway URL. When set, overrides the default in-cluster URL."
  default     = "http://forge-ai-gateway.coder.svc.cluster.local:4000"
}

variable "boundary_proxy_image" {
  type        = string
  description = "Image for the forge-boundary-proxy sidecar container."
  default     = "ghcr.io/coder/forge-boundary-proxy:latest"
}

variable "boundary_policy_configmap" {
  type        = string
  description = "Name of the ConfigMap containing the boundary proxy policy YAML."
  default     = "forge-boundary-policy"
}

variable "openbao_addr" {
  type        = string
  description = "OpenBao server address. When empty, the init container is skipped."
  default     = ""
}

variable "openbao_role" {
  type        = string
  description = "OpenBao Kubernetes auth role for workspace pods."
  default     = "forge-workspace"
}

data "coder_parameter" "cpu" {
  name         = "cpu"
  display_name = "CPU"
  description  = "The number of CPU cores"
  default      = "2"
  icon         = "/icon/memory.svg"
  mutable      = true
  option {
    name  = "2 Cores"
    value = "2"
  }
  option {
    name  = "4 Cores"
    value = "4"
  }
  option {
    name  = "6 Cores"
    value = "6"
  }
  option {
    name  = "8 Cores"
    value = "8"
  }
}

data "coder_parameter" "memory" {
  name         = "memory"
  display_name = "Memory"
  description  = "The amount of memory in GB"
  default      = "2"
  icon         = "/icon/memory.svg"
  mutable      = true
  option {
    name  = "2 GB"
    value = "2"
  }
  option {
    name  = "4 GB"
    value = "4"
  }
  option {
    name  = "6 GB"
    value = "6"
  }
  option {
    name  = "8 GB"
    value = "8"
  }
}

data "coder_parameter" "home_disk_size" {
  name         = "home_disk_size"
  display_name = "Home disk size"
  description  = "The size of the home disk in GB"
  default      = "10"
  type         = "number"
  icon         = "/emojis/1f4be.png"
  mutable      = false
  validation {
    min = 1
    max = 99999
  }
}

data "coder_parameter" "ai_mode" {
  name         = "ai_mode"
  display_name = "AI Mode"
  description  = "Enable AI mode (aibridge + boundary + Atomic). Routes LLM traffic through the in-cluster aibridge proxy and activates the atomic-cursor commit hook."
  type         = "bool"
  default      = "false"
  mutable      = true
  icon         = "/emojis/1f916.png"
}

provider "kubernetes" {
  # Authenticate via ~/.kube/config or a Coder-specific ServiceAccount, depending on admin preferences.
  config_path = var.use_kubeconfig == true ? "~/.kube/config" : null
}

data "coder_workspace" "me" {}
data "coder_workspace_owner" "me" {}

locals {
  # Resolve the aibridge base URL, preferring an operator-set env var over the
  # Terraform variable so that cluster admins can override it without a plan.
  aibridge_base = coalesce(var.aibridge_url, "http://aibridge.svc.cluster.local")
  # When ai_mode=true use the dedicated AI Gateway; fall back to aibridge for legacy.
  ai_gateway_base = coalesce(var.ai_gateway_url, local.aibridge_base)
}

resource "coder_agent" "main" {
  os   = "linux"
  arch = "amd64"

  startup_script = <<-EOT
    set -e
    bash /home/coder/scripts/startup.sh
  EOT

  env = {
    # AI_MODE surfaces the parameter value to the startup script and
    # to any tooling that reads it at runtime.
    AI_MODE = data.coder_parameter.ai_mode.value

    # When ai_mode is true, route OpenAI and Anthropic SDK calls through
    # the AI Gateway so all LLM traffic is intercepted and audited.
    # No *_API_KEY literals are set here; keys are injected by ESO secrets.
    OPENAI_BASE_URL    = data.coder_parameter.ai_mode.value == "true" ? "${local.ai_gateway_base}/v1" : ""
    ANTHROPIC_BASE_URL = data.coder_parameter.ai_mode.value == "true" ? "${local.ai_gateway_base}/anthropic" : ""
    # Route all HTTP/HTTPS through the boundary proxy when ai_mode=true.
    HTTP_PROXY  = data.coder_parameter.ai_mode.value == "true" ? "http://localhost:8888" : ""
    HTTPS_PROXY = data.coder_parameter.ai_mode.value == "true" ? "http://localhost:8888" : ""
    # localhost and cluster-internal addresses bypass the proxy.
    NO_PROXY = data.coder_parameter.ai_mode.value == "true" ? "localhost,127.0.0.1,.cluster.local,${local.ai_gateway_base}" : ""
  }

  metadata {
    display_name = "CPU Usage"
    key          = "0_cpu_usage"
    script       = "coder stat cpu"
    interval     = 10
    timeout      = 1
  }

  metadata {
    display_name = "RAM Usage"
    key          = "1_ram_usage"
    script       = "coder stat mem"
    interval     = 10
    timeout      = 1
  }

  metadata {
    display_name = "Home Disk"
    key          = "3_home_disk"
    script       = "coder stat disk --path $${HOME}"
    interval     = 60
    timeout      = 1
  }

  metadata {
    display_name = "CPU Usage (Host)"
    key          = "4_cpu_usage_host"
    script       = "coder stat cpu --host"
    interval     = 10
    timeout      = 1
  }

  metadata {
    display_name = "Memory Usage (Host)"
    key          = "5_mem_usage_host"
    script       = "coder stat mem --host"
    interval     = 10
    timeout      = 1
  }

  metadata {
    display_name = "Load Average (Host)"
    key          = "6_load_host"
    script       = <<EOT
      echo "`cat /proc/loadavg | awk '{ print $1 }'` `nproc`" | awk '{ printf "%0.2f", $1/$2 }'
    EOT
    interval     = 60
    timeout      = 1
  }
}

# Open in Cursor via the coder:// deep-link URI scheme.
resource "coder_app" "cursor" {
  agent_id     = coder_agent.main.id
  slug         = "cursor"
  display_name = "Open in Cursor"
  icon         = "/icon/cursor.svg"
  url          = "cursor://"
  external     = true
}

# code-server remains available as a fallback browser IDE.
resource "coder_app" "code-server" {
  agent_id     = coder_agent.main.id
  slug         = "code-server"
  display_name = "code-server"
  icon         = "/icon/code.svg"
  url          = "http://localhost:13337?folder=/home/coder"
  subdomain    = false
  share        = "owner"

  healthcheck {
    url       = "http://localhost:13337/healthz"
    interval  = 3
    threshold = 10
  }
}

resource "kubernetes_persistent_volume_claim_v1" "home" {
  metadata {
    name      = "coder-${data.coder_workspace.me.id}-home"
    namespace = var.namespace
    labels = {
      "app.kubernetes.io/name"     = "coder-pvc"
      "app.kubernetes.io/instance" = "coder-pvc-${data.coder_workspace.me.id}"
      "app.kubernetes.io/part-of"  = "coder"
      "com.coder.resource"         = "true"
      "com.coder.workspace.id"     = data.coder_workspace.me.id
      "com.coder.workspace.name"   = data.coder_workspace.me.name
      "com.coder.user.id"          = data.coder_workspace_owner.me.id
      "com.coder.user.username"    = data.coder_workspace_owner.me.name
    }
    annotations = {
      "com.coder.user.email" = data.coder_workspace_owner.me.email
    }
  }
  wait_until_bound = false
  spec {
    access_modes = ["ReadWriteOnce"]
    resources {
      requests = {
        storage = "${data.coder_parameter.home_disk_size.value}Gi"
      }
    }
  }
}

resource "kubernetes_deployment_v1" "main" {
  count = data.coder_workspace.me.start_count
  depends_on = [
    kubernetes_persistent_volume_claim_v1.home
  ]
  wait_for_rollout = false
  metadata {
    name      = "coder-${data.coder_workspace.me.id}"
    namespace = var.namespace
    labels = {
      "app.kubernetes.io/name"     = "coder-workspace"
      "app.kubernetes.io/instance" = "coder-workspace-${data.coder_workspace.me.id}"
      "app.kubernetes.io/part-of"  = "coder"
      "com.coder.resource"         = "true"
      "com.coder.workspace.id"     = data.coder_workspace.me.id
      "com.coder.workspace.name"   = data.coder_workspace.me.name
      "com.coder.user.id"          = data.coder_workspace_owner.me.id
      "com.coder.user.username"    = data.coder_workspace_owner.me.name
    }
    annotations = {
      "com.coder.user.email" = data.coder_workspace_owner.me.email
    }
  }

  spec {
    replicas = 1
    selector {
      match_labels = {
        "app.kubernetes.io/name"     = "coder-workspace"
        "app.kubernetes.io/instance" = "coder-workspace-${data.coder_workspace.me.id}"
        "app.kubernetes.io/part-of"  = "coder"
        "com.coder.resource"         = "true"
        "com.coder.workspace.id"     = data.coder_workspace.me.id
        "com.coder.workspace.name"   = data.coder_workspace.me.name
        "com.coder.user.id"          = data.coder_workspace_owner.me.id
        "com.coder.user.username"    = data.coder_workspace_owner.me.name
      }
    }
    strategy {
      type = "Recreate"
    }

    template {
      metadata {
        labels = {
          "app.kubernetes.io/name"     = "coder-workspace"
          "app.kubernetes.io/instance" = "coder-workspace-${data.coder_workspace.me.id}"
          "app.kubernetes.io/part-of"  = "coder"
          "com.coder.resource"         = "true"
          "com.coder.workspace.id"     = data.coder_workspace.me.id
          "com.coder.workspace.name"   = data.coder_workspace.me.name
          "com.coder.user.id"          = data.coder_workspace_owner.me.id
          "com.coder.user.username"    = data.coder_workspace_owner.me.name
        }
      }
      spec {
        security_context {
          run_as_user     = 1000
          fs_group        = 1000
          run_as_non_root = true
        }

        # OpenBao init container: fetches short-lived credentials when openbao_addr is set.
        # Credentials are written to /vault/secrets/ as env-file entries.
        dynamic "init_container" {
          for_each = var.openbao_addr != "" ? [1] : []
          content {
            name  = "openbao-agent-init"
            image = "openbao/openbao:latest"
            args  = ["agent", "-config=/etc/openbao/config.hcl", "-exit-after-auth"]
            env {
              name  = "VAULT_ADDR"
              value = var.openbao_addr
            }
            env {
              name  = "VAULT_NAMESPACE"
              value = var.namespace
            }
            volume_mount {
              name       = "openbao-config"
              mount_path = "/etc/openbao"
              read_only  = true
            }
            volume_mount {
              name       = "vault-secrets"
              mount_path = "/vault/secrets"
            }
          }
        }

        container {
          name              = "dev"
          image             = "codercom/enterprise-base:ubuntu"
          image_pull_policy = "Always"
          command           = ["sh", "-c", coder_agent.main.init_script]
          security_context {
            run_as_user = "1000"
          }
          env {
            name  = "CODER_AGENT_TOKEN"
            value = coder_agent.main.token
          }
          # ATOMIC_TOKEN is populated by an External Secrets Operator (ESO) SecretStore
          # binding; it is not set in Terraform to avoid plaintext secrets in state.
          env {
            name = "ATOMIC_TOKEN"
            value_from {
              secret_key_ref {
                name     = "atomic-token"
                key      = "token"
                optional = true
              }
            }
          }
          resources {
            requests = {
              "cpu"    = "250m"
              "memory" = "512Mi"
            }
            limits = {
              "cpu"    = "${data.coder_parameter.cpu.value}"
              "memory" = "${data.coder_parameter.memory.value}Gi"
            }
          }
          volume_mount {
            mount_path = "/home/coder"
            name       = "home"
            read_only  = false
          }
        }

        # Boundary proxy sidecar: runs only in ai_mode. Enforces the egress allow-list.
        dynamic "container" {
          for_each = data.coder_parameter.ai_mode.value == "true" ? [1] : []
          content {
            name  = "boundary-proxy"
            image = var.boundary_proxy_image
            security_context {
              run_as_user                = "1000"
              allow_privilege_escalation = false
            }
            env {
              name  = "FORGE_BOUNDARY_LISTEN_ADDR"
              value = ":8888"
            }
            env {
              name  = "FORGE_BOUNDARY_POLICY_PATH"
              value = "/etc/forge-boundary/policy.yaml"
            }
            env {
              name  = "FORGE_WORKSPACE_ID"
              value = data.coder_workspace.me.id
            }
            env {
              name  = "FORGE_USER_ID"
              value = data.coder_workspace_owner.me.id
            }
            volume_mount {
              name       = "boundary-policy"
              mount_path = "/etc/forge-boundary"
              read_only  = true
            }
            resources {
              requests = {
                "cpu"    = "50m"
                "memory" = "64Mi"
              }
              limits = {
                "cpu"    = "200m"
                "memory" = "256Mi"
              }
            }
          }
        }

        volume {
          name = "home"
          persistent_volume_claim {
            claim_name = kubernetes_persistent_volume_claim_v1.home.metadata.0.name
            read_only  = false
          }
        }

        dynamic "volume" {
          for_each = data.coder_parameter.ai_mode.value == "true" ? [1] : []
          content {
            name = "boundary-policy"
            config_map {
              name = var.boundary_policy_configmap
            }
          }
        }

        dynamic "volume" {
          for_each = var.openbao_addr != "" ? [1] : []
          content {
            name = "openbao-config"
            config_map {
              name = kubernetes_config_map_v1.openbao_config[0].metadata[0].name
            }
          }
        }

        dynamic "volume" {
          for_each = var.openbao_addr != "" ? [1] : []
          content {
            name = "vault-secrets"
            empty_dir {}
          }
        }

        affinity {
          // This affinity attempts to spread out all workspace pods evenly across
          // nodes.
          pod_anti_affinity {
            preferred_during_scheduling_ignored_during_execution {
              weight = 1
              pod_affinity_term {
                topology_key = "kubernetes.io/hostname"
                label_selector {
                  match_expressions {
                    key      = "app.kubernetes.io/name"
                    operator = "In"
                    values   = ["coder-workspace"]
                  }
                }
              }
            }
          }
        }
      }
    }
  }
}

# OpenBao agent config ConfigMap: created only when openbao_addr is non-empty.
# The init container mounts this and exits after auth, writing credentials to
# the vault-secrets emptyDir shared with the dev container.
resource "kubernetes_config_map_v1" "openbao_config" {
  count = var.openbao_addr != "" ? 1 : 0

  metadata {
    name      = "forge-openbao-agent-config-${data.coder_workspace.me.id}"
    namespace = var.namespace
  }

  data = {
    "config.hcl" = <<-EOT
      vault {
        address = "${var.openbao_addr}"
      }
      auto_auth {
        method "kubernetes" {
          mount_path = "auth/kubernetes"
          config {
            role = "${var.openbao_role}"
          }
        }
      }
      template {
        destination = "/vault/secrets/forge-env"
        contents    = <<EOF
{{- with secret "secret/forge/workspace" -}}
FORGE_ATOMIC_TOKEN={{ .Data.data.atomic_token }}
{{ end }}
EOF
      }
    EOT
  }
}
