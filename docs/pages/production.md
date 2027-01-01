# Production Setup

## systemd Service

```bash
sudo mkdir -p /etc/deploq

# Create config
sudo tee /etc/deploq/deploq.yaml << 'EOF'
listen: ":9090"
projects:
  my-app:
    path: /home/deploy/my-app
    branch: main
    secret: "${DEPLOQ_SECRET_MY_APP}"
EOF

# Create secrets
echo "DEPLOQ_SECRET_MY_APP=$(openssl rand -hex 20)" | sudo tee /etc/deploq/env
sudo chmod 600 /etc/deploq/env

# Create the user and folder that the service uses
sudo useradd --system --create-home --groups docker deploy
sudo mkdir -p /opt/deploq

# Clone the project as that user
sudo -u deploy git clone https://github.com/you/my-app.git /home/deploy/my-app

# Install service
sudo curl -fsSL https://raw.githubusercontent.com/us/deploq/main/scripts/deploq.service \
  -o /etc/systemd/system/deploq.service
sudo systemctl daemon-reload
sudo systemctl enable --now deploq
```

The user must be able to fetch each project's `origin`. Membership in the `docker` group is as powerful as root on that server.

Before you stop or restart the service, check that no deploy runs, because systemd stops it too. From v0.1.2 on, this prints nothing when it is safe, and an error when the server or the project name is wrong:

```bash
curl -fsS http://localhost:9090/status/my-app | grep -o '"running":.*'
```

Do this for each project.

## Reverse Proxy (Caddy)

```
# Dedicated subdomain
deploy.example.com {
    reverse_proxy localhost:9090
}

# Path-based routing
example.com {
    handle /webhook/* {
        reverse_proxy localhost:9090
    }
    handle /health {
        reverse_proxy localhost:9090
    }
}
```

## Reverse Proxy (Nginx)

```nginx
server {
    listen 443 ssl;
    server_name deploy.example.com;

    location / {
        proxy_pass http://127.0.0.1:9090;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}
```
