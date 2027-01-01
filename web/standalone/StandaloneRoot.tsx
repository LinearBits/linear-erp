import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { configureExtensionStorageTarget } from '@linearbits/shell-kit/persistence/moduleState';
import { hostsLearnPadOnThisOrigin, serviceApiUrl } from '@linearbits/shared/api';
import { useCallback, useEffect, useMemo, useState, type FormEvent, type ReactNode } from 'react';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AppHeaderProvider } from '@linearbits/shell-kit/chrome/AppHeaderContext';
import { AppConfirmDialogHost } from '@linearbits/shell-kit/chrome/AppConfirmDialogHost';
import { ToastProvider } from '@linearbits/shell-kit/chrome/ToastProvider';
import { StandaloneSiteConfigProvider as SiteConfigProvider } from '@linearbits/shell-kit/config/siteConfigContext';
import {
  createAppRuntime,
  registerQueryRuntime,
} from '@linearbits/shell-kit/runtime/createAppRuntime';
import { RuntimeProvider } from '@linearbits/shell-kit/runtime/RuntimeContext';
import {
  publishAccountSession,
  registerAccountSessionRefresh,
} from '@linearbits/shell-kit/session/accountSession';
import {
  AuthContext,
  type AuthApi,
  type AuthProviderCapabilities,
} from '@linearbits/shell-kit/session/authContext';
import {
  closeAuthDialog,
  useAuthDialogRequest,
} from '@linearbits/shell-kit/session/authDialogStore';
import { writeSignedInHint } from '@linearbits/shell-kit/session/signedInHint';
import { DEFAULT_SITE_CONFIG } from './lib/siteConfig';
import { ErpApp } from '../apps/erp/ErpApp';

const standaloneQueryClient = new QueryClient({
  defaultOptions: {
    queries: { retry: 1, staleTime: 30_000 },
  },
});

registerQueryRuntime({
  createClient: () => standaloneQueryClient,
  Provider: QueryClientProvider,
});

function isCustomDomain(): boolean {
  if (typeof window === 'undefined') return false;
  return !hostsLearnPadOnThisOrigin(window.location.hostname);
}

function authEndpoint(path: string): string {
  return isCustomDomain() ? path : serviceApiUrl('core', path);
}

function AuthDialogHost({ auth }: { auth: AuthApi }) {
  const req = useAuthDialogRequest();
  const [identifier, setIdentifier] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  if (!req) return null;

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setSubmitting(true);
    setError(null);
    const res = await auth.signInPassword(identifier, password);
    setSubmitting(false);
    if (res.error) {
      setError(res.error);
      return;
    }
    closeAuthDialog({ signedIn: true }, req.id);
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="Sign in to Linear ERP"
      className="fixed inset-0 z-[var(--z-auth,240)] grid place-items-center bg-black/60 p-4"
    >
      <div className="w-full max-w-sm rounded-xl border border-border-default bg-surface-100 p-5 shadow-xl">
        <h2 className="text-base font-semibold text-foreground">Sign in to Linear ERP</h2>
        <p className="mt-1 text-xs text-foreground-light">
          Use your LinearBits account credentials to access your ERP workspace.
        </p>
        <form onSubmit={handleSubmit} className="mt-4 space-y-3">
          <label className="block space-y-1 text-xs">
            <span className="font-medium text-foreground-light">Email or username</span>
            <input
              type="text"
              required
              value={identifier}
              onChange={(e) => setIdentifier(e.target.value)}
              className="w-full rounded-md border border-border-default bg-surface-200 px-3 py-1.5 text-sm text-foreground"
            />
          </label>
          <label className="block space-y-1 text-xs">
            <span className="font-medium text-foreground-light">Password</span>
            <input
              type="password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="w-full rounded-md border border-border-default bg-surface-200 px-3 py-1.5 text-sm text-foreground"
            />
          </label>
          {error ? <p className="text-xs text-bad">{error}</p> : null}
          <div className="flex items-center justify-end gap-2 pt-2">
            <button
              type="button"
              onClick={() => closeAuthDialog({ signedIn: false }, req.id)}
              className="rounded-md border border-border-default px-3 py-1.5 text-xs font-medium text-foreground-light"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={submitting}
              className="rounded-md bg-accent px-3 py-1.5 text-xs font-semibold text-accent-contrast disabled:opacity-60"
            >
              {submitting ? 'Signing in…' : 'Sign in'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}

const DEFAULT_PROVIDERS: AuthProviderCapabilities = {
  google: { enabled: false, start_url: '/api/auth/oauth/google' },
  github: { enabled: false, start_url: '/api/auth/oauth/github' },
  phone: { enabled: false, channels: [] },
  wallet: { enabled: false },
  signup: { enabled: true },
};

function StandaloneAuthProvider({ children }: { children: ReactNode }) {
  const [loading, setLoading] = useState(true);
  const [userId, setUserId] = useState<string | null>(null);
  const [profile, setProfile] = useState<AuthApi['profile']>(null);
  const [epoch, setEpoch] = useState(0);

  const refreshProfile = useCallback(async () => {
    setLoading(true);
    try {
      const res = await fetch(authEndpoint('/api/auth/me'), {
        headers: { Accept: 'application/json' },
        credentials: 'include',
      });
      if (!res.ok) {
        setUserId(null);
        setProfile(null);
        writeSignedInHint(false);
        publishAccountSession({ id: null, anonymous: true });
        return;
      }
      const data = (await res.json()) as {
        user?: {
          id?: string;
          display_name?: string;
          avatar_seed?: string;
          email?: string;
          admin_role?: string;
        };
        account?: { id?: string; display_name?: string; email?: string; admin_role?: string };
        user_id?: string;
        profile?: AuthApi['profile'];
      } | null;
      const p =
        data?.profile ??
        (data?.user as AuthApi['profile']) ??
        (data?.account as AuthApi['profile']) ??
        null;
      const id = data?.user_id || p?.id || data?.user?.id || data?.account?.id || null;
      setUserId(id);
      setProfile(p);
      setEpoch((n) => n + 1);
      writeSignedInHint(Boolean(id), id ?? undefined);
      publishAccountSession({ id, anonymous: !id });
    } catch {
      setUserId(null);
      setProfile(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refreshProfile();
    return registerAccountSessionRefresh(() => void refreshProfile());
  }, [refreshProfile]);

  const auth = useMemo<AuthApi>(
    () => ({
      configured: true,
      loading,
      authUnavailable: false,
      identityEpoch: epoch,
      userId,
      profile,
      isAnonymous: !userId,
      impersonating: false,
      impersonatorEmail: null,
      stopImpersonation: async () => ({}),
      ensureSignedIn: async () => userId,
      ensureSignedInAccount: async () => userId,
      updateMyProfile: async () => ({
        error: 'Profile updates happen on your LinearBits account.',
      }),
      completeAccountClosure: () => {},
      providers: DEFAULT_PROVIDERS,
      providersLoading: false,
      providersError: false,
      authCallbackError: null,
      clearAuthCallbackError: () => {},
      startGoogleSignIn: () => {
        window.location.assign(authEndpoint('/api/auth/oauth/google'));
        return {};
      },
      startGitHubSignIn: () => {
        window.location.assign(authEndpoint('/api/auth/oauth/github'));
        return {};
      },
      startPhoneOtp: async () => ({ error: 'Phone OTP requires Core authentication.' }),
      verifyPhoneOtp: async () => ({ error: 'Phone OTP requires Core authentication.' }),
      signInWithWallet: async () => ({ error: 'Wallet login requires Core authentication.' }),
      signUpEmail: async () => ({ error: 'Sign-up happens on LinearBits.' }),
      signInPassword: async (identifier, password) => {
        try {
          const res = await fetch(authEndpoint('/api/auth/login'), {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            credentials: 'include',
            body: JSON.stringify({ identifier, email: identifier, password }),
          });
          if (!res.ok) {
            const body = (await res.json().catch(() => null)) as {
              error?: string;
              message?: string;
            } | null;
            return { error: body?.message || body?.error || 'Invalid credentials.' };
          }
          await refreshProfile();
          return {};
        } catch {
          return { error: 'Unable to reach authentication service.' };
        }
      },
      forgotPassword: async () => ({ error: 'Password resets happen on LinearBits.' }),
      resetPassword: async () => ({ error: 'Password resets happen on LinearBits.' }),
      signOut: async () => {
        await fetch(authEndpoint('/api/auth/logout'), {
          method: 'POST',
          credentials: 'include',
        }).catch(() => undefined);
        await refreshProfile();
        return {};
      },
      refreshProfile,
    }),
    [epoch, loading, profile, refreshProfile, userId],
  );

  return (
    <AuthContext.Provider value={auth}>
      {children}
      <AuthDialogHost auth={auth} />
    </AuthContext.Provider>
  );
}

export function StandaloneRoot() {
  const [runtime] = useState(() => createAppRuntime());
  const storageScope = isCustomDomain() ? 'local' : 'core';

  useEffect(() => {
    configureExtensionStorageTarget({ scope: storageScope });
  }, [storageScope]);

  return (
    <RuntimeProvider runtime={runtime}>
      <QueryClientProvider client={standaloneQueryClient}>
        <ToastProvider>
          <SiteConfigProvider
            scope={isCustomDomain() ? 'local' : 'erp'}
            defaults={DEFAULT_SITE_CONFIG}
          >
            <StandaloneAuthProvider>
              <AppHeaderProvider>
                <BrowserRouter>
                  <AppConfirmDialogHost />
                  <Routes>
                    <Route path="/erp/*" element={<ErpApp />} />
                    <Route path="*" element={<Navigate to="/erp" replace />} />
                  </Routes>
                </BrowserRouter>
              </AppHeaderProvider>
            </StandaloneAuthProvider>
          </SiteConfigProvider>
        </ToastProvider>
      </QueryClientProvider>
    </RuntimeProvider>
  );
}
