import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Button, TextInput } from '@linearbits/design/ui/formControls';
import { DialogFooter, DialogHeader, SectionedDialog } from '@linearbits/design/ui/SectionedDialog';
import { configureExtensionStorageTarget } from '@linearbits/shell-kit/persistence/moduleState';
import { hostsLearnPadOnThisOrigin, serviceApiUrl } from '@linearbits/shared/api';
import {
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type FormEvent,
  type ReactNode,
} from 'react';
import { BrowserRouter, Navigate, useMatch } from 'react-router-dom';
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
  return req ? <SignInDialog key={req.id} auth={auth} request={req} /> : null;
}

function SignInDialog({
  auth,
  request,
}: {
  auth: AuthApi;
  request: NonNullable<ReturnType<typeof useAuthDialogRequest>>;
}) {
  const titleId = useId();
  const descriptionId = useId();
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const cancel = () => closeAuthDialog({ signedIn: false }, request.id);

  const handleSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (submitting) return;
    const fields = new FormData(e.currentTarget);
    setSubmitting(true);
    setError(null);
    const res = await auth.signInPassword(
      String(fields.get('identifier')).trim(),
      String(fields.get('password')),
    );
    setSubmitting(false);
    if (res.error) {
      setError(res.error);
      return;
    }
    closeAuthDialog({ signedIn: true }, request.id);
  };

  return (
    <SectionedDialog
      open
      size="small"
      labelledBy={titleId}
      describedBy={descriptionId}
      restoreFocusTo={request.anchorRef}
      onClose={cancel}
      busy={submitting}
      className="bg-surface-100"
    >
      <form onSubmit={handleSubmit} className="min-h-0 overflow-y-auto" aria-busy={submitting}>
        <DialogHeader
          id={titleId}
          title="Sign in to Linear ERP"
          descriptionId={descriptionId}
          description="Use your LinearBits account to access your ERP workspace."
        />
        <div className="erp-sign-in-fields grid gap-3 p-4">
          <label className="grid min-w-0 gap-1 text-xs font-medium text-ink2">
            Email or username
            <TextInput
              name="identifier"
              autoComplete="username"
              autoCapitalize="none"
              required
              readOnly={submitting}
            />
          </label>
          <label className="grid min-w-0 gap-1 text-xs font-medium text-ink2">
            Password
            <TextInput
              name="password"
              type="password"
              autoComplete="current-password"
              required
              readOnly={submitting}
            />
          </label>
          {error ? (
            <p role="alert" className="col-span-full wrap-anywhere text-sm text-bad">
              {error}
            </p>
          ) : null}
        </div>
        <DialogFooter>
          <Button variant="default" onClick={cancel} disabled={submitting}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" loading={submitting}>
            {submitting ? 'Signing in…' : 'Sign in'}
          </Button>
        </DialogFooter>
      </form>
    </SectionedDialog>
  );
}

const DEFAULT_PROVIDERS: AuthProviderCapabilities = {
  google: { enabled: false, start_url: '/api/auth/oauth/google' },
  github: { enabled: false, start_url: '/api/auth/oauth/github' },
  phone: { enabled: false, channels: [] },
  wallet: { enabled: false },
  signup: { enabled: true },
};

type SessionProfile = NonNullable<AuthApi['profile']>;
type SessionResponse = SessionProfile & {
  user_id?: string;
  profile?: SessionProfile;
  account?: SessionProfile;
  user?: SessionProfile;
};

async function readSession() {
  const res = await fetch(authEndpoint('/api/auth/me'), {
    headers: { Accept: 'application/json' },
    credentials: 'include',
    cache: 'no-store',
  });
  if (!res.ok || res.status === 204) return null;
  const data = (await res.json()) as SessionResponse | null;
  if (!data || data.is_anonymous) return null;
  const profile = data.profile ?? data.user ?? data.account ?? (data.id ? data : null);
  const id = profile?.id || data.user_id;
  if (profile?.is_anonymous || typeof id !== 'string' || !id.trim()) return null;
  return { id, profile };
}

function StandaloneAuthProvider({ children }: { children: ReactNode }) {
  const [loading, setLoading] = useState(true);
  const [userId, setUserId] = useState<string | null>(null);
  const [profile, setProfile] = useState<AuthApi['profile']>(null);
  const [epoch, setEpoch] = useState(0);

  const version = useRef(0);
  const verifySession = useCallback(async () => {
    const current = ++version.current;
    setLoading(true);
    const session = await readSession().catch(() => null);
    if (current !== version.current) return false;
    const id = session?.id ?? null;
    setUserId(id);
    setProfile(session?.profile ?? null);
    setEpoch((n) => n + 1);
    writeSignedInHint(Boolean(id), id ?? undefined);
    publishAccountSession({ id, anonymous: !id });
    setLoading(false);
    return Boolean(id);
  }, []);

  const refreshProfile = useCallback(async () => {
    await verifySession();
  }, [verifySession]);

  useEffect(() => {
    void refreshProfile();
    const unsubscribe = registerAccountSessionRefresh(() => void refreshProfile());
    return () => {
      version.current++;
      unsubscribe();
    };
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
            body: JSON.stringify({ email: identifier, password }),
          });
          if (!res.ok) {
            const body = (await res.json().catch(() => null)) as {
              error?: string | { message?: string };
              message?: string;
            } | null;
            const error = typeof body?.error === 'string' ? body.error : body?.error?.message;
            return { error: body?.message || error || 'Invalid credentials.' };
          }
          if (!(await verifySession())) {
            return { error: 'Your session could not be verified. Please sign in again.' };
          }
          return {};
        } catch {
          return { error: 'Unable to reach authentication service.' };
        }
      },
      forgotPassword: async () => ({ error: 'Password resets happen on LinearBits.' }),
      resetPassword: async () => ({ error: 'Password resets happen on LinearBits.' }),
      signOut: async () => {
        const response = await fetch(authEndpoint('/api/auth/logout'), {
          method: 'POST',
          credentials: 'include',
        }).catch(() => null);
        if (!response || (!response.ok && response.status !== 401) || (await verifySession())) {
          return { error: 'Could not sign out. Please try again.' };
        }
        return {};
      },
      refreshProfile,
    }),
    [epoch, loading, profile, refreshProfile, userId, verifySession],
  );

  return (
    <AuthContext.Provider value={auth}>
      {children}
      <AuthDialogHost auth={auth} />
    </AuthContext.Provider>
  );
}

function StandaloneRoutes() {
  return useMatch('/erp/*') ? <ErpApp /> : <Navigate to="/erp" replace />;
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
                  <StandaloneRoutes />
                </BrowserRouter>
              </AppHeaderProvider>
            </StandaloneAuthProvider>
          </SiteConfigProvider>
        </ToastProvider>
      </QueryClientProvider>
    </RuntimeProvider>
  );
}
