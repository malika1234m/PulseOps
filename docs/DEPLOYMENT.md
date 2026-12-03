# Deploy PulseOps on AWS EC2

The included deployment setup runs Docker Compose on Ubuntu and terminates HTTPS on a host Nginx server.

1. On an existing Ubuntu EC2 instance, install Docker Engine, the Compose plugin, Nginx, and Certbot with its Nginx integration. Configure a security group with HTTP/HTTPS ingress and restrict SSH to your admin address or use Systems Manager. Require IMDSv2 and consider disabling metadata when unused.
2. Point your DNS record to the instance. Clone the repository and create `.env` following the README. Set `COOKIE_SECURE=true`. Use the Compose default port 8088 or update the host Nginx upstream to match your configured app port.
3. Start the stack with `docker compose up -d --build` and check `docker compose ps`. Validate the upstream with `curl -fsS http://127.0.0.1:8088/` on the host.
4. Copy `infrastructure/nginx/ec2.conf` into `/etc/nginx/sites-available/pulseops`, replace the example domain, and symlink it into `/etc/nginx/sites-enabled/pulseops`. Run `sudo nginx -t && sudo systemctl reload nginx`.
5. Issue the certificate with `sudo certbot --nginx --redirect -d pulseops.example.com` using your real domain. Test renewal with `sudo certbot renew --dry-run`.
6. Verify registration, a live check, and a public status page over HTTPS. Leave PostgreSQL, Prometheus, and Grafana private. Access the observability profile through SSH port forwarding when needed.

Back up the database with `pg_dump` and test restores before changing infrastructure or upgrading PostgreSQL. Keep the environment file readable by the deployment user only. Restart or rebuild deliberately and check the health endpoint after deployment. For email, verify that your relay supports STARTTLS and that the instance can reach its submission port.
