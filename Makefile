.PHONY: dev-backend dev-frontend build-backend build-frontend build \
        verify-backend verify-frontend verify hooks-install

dev-backend:
	$(MAKE) -C backend run

dev-frontend:
	npm --prefix frontend run dev

build-backend:
	$(MAKE) -C backend build

build-frontend:
	npm --prefix frontend run build

build: build-backend build-frontend

verify-backend:
	$(MAKE) -C backend lint
	$(MAKE) -C backend test

verify-frontend:
	npm --prefix frontend run verify

verify: verify-backend verify-frontend

hooks-install:
	lefthook install
