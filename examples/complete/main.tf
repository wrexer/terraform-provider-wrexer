terraform {
  required_providers {
    wrexer = {
      source = "wrexer/wrexer"
    }
    local = {
      source = "hashicorp/local"
    }
  }
}

provider "wrexer" {}

variable "ssh_public_key" {
  type        = string
  description = "Your SSH public key (e.g., from ~/.ssh/id_ed25519.pub)."
  default     = ""
}

# 1. Database -> App -> Alias
resource "wrexer_database" "main" {
  name    = "shop-db"
  engine  = "postgres"
  plan_id = "db-small"

  lifecycle {
    prevent_destroy = true
  }
}

resource "wrexer_app" "api" {
  name     = "shop-api"
  image    = "nginx:alpine"
  port     = 80
  plan_id  = "p-small"
  replicas = 1
  alias    = "my-tf-shop-api"

  connected_database_id = wrexer_database.main.id

  autoscale {
    min_replicas = 1
    max_replicas = 3
    cpu_target   = 70
  }

  env = {
    NODE_ENV = "production"
  }
}

# 2. Firecracker MicroVM + Persistent LVM Volume + Auto-generated Ansible Inventory
resource "wrexer_vm" "worker" {
  name           = "tf-worker"
  plan_id        = "vm-micro"
  os_id          = "ubuntu-24.04"
  disk_size_gb   = 5
  http_port      = 8080
  ssh_public_key = var.ssh_public_key != "" ? var.ssh_public_key : null
}

resource "wrexer_vm_volume" "data" {
  name    = "worker-data"
  size_gb = 5
}

resource "wrexer_vm_volume_attachment" "data" {
  volume_id       = wrexer_vm_volume.data.id
  vm_id           = wrexer_vm.worker.id
  manage_vm_power = true
}

resource "local_file" "ansible_inventory" {
  filename = "${path.module}/inventory.ini"
  content  = <<-EOT
    [workers]
    ${wrexer_vm.worker.name} ansible_host=${wrexer_vm.worker.ssh_host} ansible_port=${wrexer_vm.worker.ssh_port} ansible_user=${wrexer_vm.worker.username}
  EOT
}

# 3. Managed Kubernetes Cluster (chain kubeconfig into kubernetes/helm providers!)
resource "wrexer_cluster" "k8s" {
  name    = "tf-cluster"
  plan_id = "vc-starter"
}

output "api_url" {
  value = wrexer_app.api.alias_url
}

output "db_connection_url" {
  value     = wrexer_database.main.connection_url
  sensitive = true
}

output "vm_ssh_command" {
  value = wrexer_vm.worker.ssh_command
}

output "cluster_kubeconfig" {
  value     = wrexer_cluster.k8s.kubeconfig
  sensitive = true
}
