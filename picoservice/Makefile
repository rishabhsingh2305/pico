.PHONY: build test test-integration fmt fmt-check vet check tidy run analytics media-cleanup invoke deploy ship url indexes clean

# Load local development configuration for selected commands. Deployment stays
# explicit so local .env values cannot be deployed accidentally.
#
# APP_ENV selects application and deployment env files:
#   make run APP_ENV=dev    -> ./dev.env
#   make ship APP_ENV=prod  -> ./prod.env + ./prod.deploy.env
# With APP_ENV unset, ./.env and ./deploy.env are used.
APP_ENV ?=
ifeq ($(APP_ENV),)
ENV_FILE ?= ./.env
DEPLOY_ENV_FILE ?= ./deploy.env
else
ENV_FILE ?= ./$(APP_ENV).env
DEPLOY_ENV_FILE ?= ./$(APP_ENV).deploy.env
endif
LOAD_ENV = set -a; if [ -f "$(ENV_FILE)" ]; then . "$(ENV_FILE)"; elif [ -n "$(APP_ENV)" ]; then echo "$(ENV_FILE) is missing; copy sample.env to $(ENV_FILE)"; exit 1; fi; set +a;
LOAD_DEPLOY_ENV = set -a; if [ -f "$(DEPLOY_ENV_FILE)" ]; then . "$(DEPLOY_ENV_FILE)"; elif [ -n "$(APP_ENV)" ]; then echo "$(DEPLOY_ENV_FILE) is missing; copy sample.$(APP_ENV).deploy.env to $(DEPLOY_ENV_FILE)"; exit 1; fi; set +a;

build:
	sam build

test:
	go test ./...

test-integration:
	@$(LOAD_ENV) \
	test -n "$$MONGODB_TEST_URI" || (echo "MONGODB_TEST_URI is required"; exit 1); \
	go test ./test/dao/mongodb -run Integration -count=1

fmt:
	gofmt -w .

fmt-check:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt required for:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

vet:
	go vet ./...

check: fmt-check vet test

tidy:
	go mod tidy

run:
	@$(LOAD_ENV) go run ./cmd/server

analytics:
	@$(LOAD_ENV) go run ./cmd/analytics $(ARGS)

media-cleanup:
	@$(LOAD_ENV) \
	test -n "$$MONGODB_URI" || (echo "MONGODB_URI is required"; exit 1); \
	test -n "$$MONGODB_DATABASE" || (echo "MONGODB_DATABASE is required"; exit 1); \
	go run ./cmd/media-cleanup

invoke:
	@$(LOAD_ENV) \
	test -n "$$MONGODB_URI" || (echo "MONGODB_URI is required"; exit 1); \
	test -n "$$JWT_SECRET" || (echo "JWT_SECRET is required"; exit 1); \
	test -n "$$PUBLIC_BASE_URL" || (echo "PUBLIC_BASE_URL is required"; exit 1); \
	test -n "$$EMAIL_FROM" || (echo "EMAIL_FROM is required"; exit 1); \
	test -n "$$SMTP_ADDR" || (echo "SMTP_ADDR is required"; exit 1); \
	test -n "$$BUNNY_API_KEY" || (echo "BUNNY_API_KEY is required"; exit 1); \
	test -n "$$MEDIA_S3_ENDPOINT" || (echo "MEDIA_S3_ENDPOINT is required"; exit 1); \
	test -n "$$MEDIA_S3_REGION" || (echo "MEDIA_S3_REGION is required"; exit 1); \
	test -n "$$MEDIA_S3_BUCKET" || (echo "MEDIA_S3_BUCKET is required"; exit 1); \
	test -n "$$MEDIA_S3_KEY_ID" || (echo "MEDIA_S3_KEY_ID is required"; exit 1); \
	test -n "$$MEDIA_S3_APPLICATION_KEY" || (echo "MEDIA_S3_APPLICATION_KEY is required"; exit 1); \
	test -n "$$MEDIA_CDN_BASE_URL" || (echo "MEDIA_CDN_BASE_URL is required"; exit 1); \
	params="MongoDBURI=$$MONGODB_URI MongoDBDatabase=$$MONGODB_DATABASE JwtSecret=$$JWT_SECRET PublicBaseURL=$$PUBLIC_BASE_URL EmailFrom=$$EMAIL_FROM SmtpAddr=$$SMTP_ADDR BunnyApiKey=$$BUNNY_API_KEY MediaS3Endpoint=$$MEDIA_S3_ENDPOINT MediaS3Region=$$MEDIA_S3_REGION MediaS3Bucket=$$MEDIA_S3_BUCKET MediaS3KeyId=$$MEDIA_S3_KEY_ID MediaS3ApplicationKey=$$MEDIA_S3_APPLICATION_KEY MediaCDNBaseURL=$$MEDIA_CDN_BASE_URL"; \
	if [ -n "$$CORS_ALLOWED_ORIGINS" ]; then params="$$params CorsAllowedOrigins=$$CORS_ALLOWED_ORIGINS"; fi; \
	if [ -n "$$SMTP_USERNAME" ]; then params="$$params SmtpUsername=$$SMTP_USERNAME SmtpPassword=$$SMTP_PASSWORD"; fi; \
	if [ -n "$$SHORT_BASE_URL" ]; then params="$$params ShortBaseURL=$$SHORT_BASE_URL"; fi; \
	sam local invoke ApiFunction -e events/function-url.json --parameter-overrides "$$params"

deploy:
	@test -n "$$MONGODB_URI" || (echo "MONGODB_URI is required"; exit 1)
	@test -n "$$MONGODB_DATABASE" || (echo "MONGODB_DATABASE is required"; exit 1)
	@test -n "$$JWT_SECRET" || (echo "JWT_SECRET is required"; exit 1)
	@test -n "$$PUBLIC_BASE_URL" || (echo "PUBLIC_BASE_URL is required"; exit 1)
	@test -n "$$EMAIL_FROM" || (echo "EMAIL_FROM is required"; exit 1)
	@test -n "$$SMTP_ADDR" || (echo "SMTP_ADDR is required"; exit 1)
	@test -n "$$BUNNY_API_KEY" || (echo "BUNNY_API_KEY is required"; exit 1)
	@test -n "$$MEDIA_S3_ENDPOINT" || (echo "MEDIA_S3_ENDPOINT is required"; exit 1)
	@test -n "$$MEDIA_S3_REGION" || (echo "MEDIA_S3_REGION is required"; exit 1)
	@test -n "$$MEDIA_S3_BUCKET" || (echo "MEDIA_S3_BUCKET is required"; exit 1)
	@test -n "$$MEDIA_S3_KEY_ID" || (echo "MEDIA_S3_KEY_ID is required"; exit 1)
	@test -n "$$MEDIA_S3_APPLICATION_KEY" || (echo "MEDIA_S3_APPLICATION_KEY is required"; exit 1)
	@test -n "$$MEDIA_CDN_BASE_URL" || (echo "MEDIA_CDN_BASE_URL is required"; exit 1)
	@if [ -n "$$SMTP_USERNAME" ] && [ -z "$$SMTP_PASSWORD" ] || [ -z "$$SMTP_USERNAME" ] && [ -n "$$SMTP_PASSWORD" ]; then \
		echo "Set both SMTP_USERNAME and SMTP_PASSWORD, or neither."; exit 1; \
	fi
	@params="MongoDBURI=$$MONGODB_URI MongoDBDatabase=$$MONGODB_DATABASE JwtSecret=$$JWT_SECRET PublicBaseURL=$$PUBLIC_BASE_URL EmailFrom=$$EMAIL_FROM SmtpAddr=$$SMTP_ADDR SmtpUsername=$$SMTP_USERNAME SmtpPassword=$$SMTP_PASSWORD CorsAllowedOrigins=$$CORS_ALLOWED_ORIGINS ShortBaseURL=$$SHORT_BASE_URL BunnyApiKey=$$BUNNY_API_KEY BunnyPullZoneId=$$BUNNY_PULL_ZONE_ID MediaS3Endpoint=$$MEDIA_S3_ENDPOINT MediaS3Region=$$MEDIA_S3_REGION MediaS3Bucket=$$MEDIA_S3_BUCKET MediaS3KeyId=$$MEDIA_S3_KEY_ID MediaS3ApplicationKey=$$MEDIA_S3_APPLICATION_KEY MediaCDNBaseURL=$$MEDIA_CDN_BASE_URL"; \
	sam deploy --parameter-overrides "$$params"

ship:
	APP_ENV=$(APP_ENV) APP_ENV_FILE=$(ENV_FILE) DEPLOY_ENV_FILE=$(DEPLOY_ENV_FILE) ./scripts/deploy.sh $(ARGS)

url:
	@$(LOAD_DEPLOY_ENV) aws cloudformation describe-stacks --stack-name "$${STACK_NAME:-picoservice}" --query "Stacks[0].Outputs[?OutputKey=='FunctionUrl'].OutputValue" --output text

indexes:
	@$(LOAD_ENV) \
	test -n "$$MONGODB_URI" || (echo "MONGODB_URI is required"; exit 1); \
	test -n "$$MONGODB_DATABASE" || (echo "MONGODB_DATABASE is required"; exit 1); \
	go run ./cmd/indexes

clean:
	rm -rf .aws-sam
