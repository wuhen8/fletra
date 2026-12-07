package main

import "github.com/wuhen8/fletra/internal/auth"

// Compatibility layer for host authentication. The credential resolution and
// auth-method planning live in internal/auth.

type AuthOverride = auth.Override

type authPlan = auth.Plan

type resolvedAuth = auth.Resolved

func resolveHost(store *Store, host HostConfig) resolvedAuth {
	return auth.Resolve(store, host)
}

func credentialSummary(store *Store, host HostConfig) (label, keySource, passwordSource, credentialID, credentialName string, hasKey, hasPassword bool) {
	return auth.Summary(store, host)
}

func defaultCredentialUsername(store *Store) string {
	return auth.DefaultCredentialUsername(store)
}

func buildAuthPlan(store *Store, host HostConfig) (*authPlan, error) {
	return auth.BuildPlan(store, host)
}

func buildAuthPlanOverride(store *Store, host HostConfig, override *AuthOverride) (*authPlan, error) {
	return auth.BuildPlanOverride(store, host, override)
}
