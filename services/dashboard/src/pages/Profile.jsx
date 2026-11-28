import { useEffect, useState } from 'react';
import { useMutation } from '@tanstack/react-query';
import { useMe } from '../context/MeContext';
import { useApp } from '../context/AppContext';
import { useToast } from '../context/ToastContext';
import { downloadBlob } from '../utils/csv';
import { changeEmail, changePassword, deleteCurrentUser, exportOrganizationData, patchMe } from '../api/client';
import { PERM } from '../api/permissions';
import {
  useDestructiveConfirm,
  DestructiveConfirmModal,
} from '../components/DestructiveConfirm';
import { DangerSection } from '../components/DangerSection';

const DISPLAY_NAME_MAX = 120;

// "Manage me" surface: read-only profile + GDPR Art. 15/20 export +
// Art. 17 self-erasure. Organization-level destructive actions (delete
// organization, transfer ownership) live under /settings/organization —
// they're org admin, not personal.
export default function Profile() {
  const { me, can, refresh } = useMe();
  const { orgName, onLogout } = useApp();
  const { toast } = useToast();

  return (
    <div style={{ padding: 24, color: 'var(--color-text-mid)' }}>
      <h1 style={{ margin: 0, color: 'var(--color-text)', fontSize: 22, fontWeight: 700 }}>My Profile</h1>
      <p style={{ marginTop: 4, marginBottom: 24, color: 'var(--color-text-muted)', fontSize: 13 }}>
        Your AxiaOps account, data export, and self-erasure controls.
      </p>

      <Section title="Profile">
        <DisplayNameField currentName={me?.name || ''} refresh={refresh} toast={toast} />
        <Field label="Email" value={me?.email || '—'} />
        <Field label="Role" value={me?.role || '—'} />
        <Field label="Organization" value={me?.organization?.name || orgName || me?.organization_id || '—'} />
      </Section>

      <CredentialsSection me={me} refresh={refresh} toast={toast} />

      {can(PERM.DATA_EXPORT) && <ExportSection toast={toast} />}

      <DeleteUserSection
        email={me?.email}
        toast={toast}
        onLogout={onLogout}
      />
    </div>
  );
}

// DisplayNameField is an inline edit form for the user's display name.
// "Save" enables only when the trimmed value differs from the current one;
// success path refreshes MeContext so the avatar menu + audit metadata
// pick up the new value on the next API call. Empty is intentionally
// allowed — the server treats "" as unset and the dashboard falls back
// to the email local-part for rendering.
function DisplayNameField({ currentName, refresh, toast }) {
  const [value, setValue] = useState(currentName);
  const [error, setError] = useState('');

  // Sync local state when MeContext refreshes (e.g. after a successful
  // save from another tab). Without this, a fresh /v1/me arriving from
  // outside this component would silently desync the input.
  useEffect(() => { setValue(currentName); }, [currentName]);

  const mutation = useMutation({
    mutationFn: (name) => patchMe({ name }),
    onSuccess: () => {
      setError('');
      toast('Display name updated.', 'success');
      // refresh() re-fetches /v1/me; the useEffect above then resets the
      // input to the server-canonical (trimmed) value.
      refresh();
    },
    onError: (err) => {
      if (err.status === 400) {
        setError(err.body || 'Name must be 0–120 visible characters.');
      } else {
        setError(err.body || err.message || 'Failed to update name.');
      }
    },
  });

  const trimmed = value.trim();
  const dirty = trimmed !== currentName.trim();
  const tooLong = [...trimmed].length > DISPLAY_NAME_MAX;
  const canSave = dirty && !tooLong && !mutation.isPending;

  const onSubmit = (e) => {
    e.preventDefault();
    if (!canSave) return;
    setError('');
    mutation.mutate(trimmed);
  };

  return (
    <form onSubmit={onSubmit} style={{ display: 'flex', flexDirection: 'column', gap: 6, padding: '6px 0' }}>
      <div style={{ display: 'flex', gap: 12, alignItems: 'center', flexWrap: 'wrap' }}>
        <label htmlFor="display-name" style={{ width: 96, color: 'var(--color-text-muted)', fontSize: 13 }}>
          Display name
        </label>
        <input
          id="display-name"
          type="text"
          value={value}
          onChange={(e) => setValue(e.target.value)}
          placeholder="(unset — falls back to email)"
          maxLength={DISPLAY_NAME_MAX + 1}
          autoComplete="name"
          disabled={mutation.isPending}
          style={{
            flex: '1 1 240px',
            padding: '6px 10px',
            borderRadius: 6,
            border: '1px solid var(--color-border)',
            backgroundColor: 'var(--color-surface)',
            color: 'var(--color-text)',
            fontSize: 13,
          }}
        />
        <button type="submit" disabled={!canSave} style={primaryButton(!canSave)}>
          {mutation.isPending ? 'Saving…' : 'Save'}
        </button>
      </div>
      {tooLong && (
        <div style={{ marginLeft: 108, fontSize: 11, color: 'var(--color-error)' }}>
          {`${[...trimmed].length} of ${DISPLAY_NAME_MAX} characters — too long.`}
        </div>
      )}
      {error && (
        <div style={{ marginLeft: 108 }}>
          <InlineBanner color={'var(--color-error)'} bg="rgba(239,68,68,0.15)">{error}</InlineBanner>
        </div>
      )}
    </form>
  );
}

// credentialErrorMessage turns the auth endpoints' JSON error body
// ({error, message}) into a user-facing string, with friendlier copy for the
// codes a user can act on.
function credentialErrorMessage(err, fallback) {
  let code = '';
  let message = '';
  try {
    const parsed = JSON.parse(err.body || '{}');
    code = parsed.error || '';
    message = parsed.message || '';
  } catch {
    message = err.body || '';
  }
  switch (code) {
    case 'invalid_credentials': return 'Current password is incorrect.';
    case 'rate_limited': return 'Too many attempts. Wait a minute and try again.';
    case 'email_taken': return 'That email is already registered.';
    case 'sso_managed': return 'Your credentials are managed by your identity provider.';
    case 'unauthorized': return 'Your session has expired. Sign in again.';
    default: return message || err.message || fallback;
  }
}

// CredentialsSection: self-service change email / password. Local-password
// sessions only — SSO identities are managed by the IdP, and DEV_MODE has no
// session to re-authenticate against. Both forms require the current password
// and sign out the user's other devices on success.
function CredentialsSection({ me, refresh, toast }) {
  const authMode = me?.auth_mode || '';
  if (authMode === 'sso') {
    return (
      <Section title="Email & Password">
        <p style={{ margin: 0, fontSize: 12, color: 'var(--color-text-mid)', lineHeight: '18px' }}>
          You signed in with single sign-on. Your email and password are managed by your identity provider.
        </p>
      </Section>
    );
  }
  if (authMode !== 'password' && authMode !== 'bootstrap') return null;
  return (
    <Section title="Email & Password">
      <ChangeEmailForm currentEmail={me?.email || ''} refresh={refresh} toast={toast} />
      <div style={{ height: 1, backgroundColor: 'var(--color-border)', margin: '12px 0' }} />
      <ChangePasswordForm toast={toast} />
      <p style={{ marginBottom: 0, marginTop: 12, fontSize: 11, color: 'var(--color-text-muted)' }}>
        Changing either signs you out of your other devices.
      </p>
    </Section>
  );
}

const inputStyle = {
  padding: '6px 10px',
  borderRadius: 6,
  border: '1px solid var(--color-border)',
  backgroundColor: 'var(--color-surface)',
  color: 'var(--color-text)',
  fontSize: 13,
};

function FormRow({ id, label, children }) {
  return (
    <div style={{ display: 'flex', gap: 12, alignItems: 'center', flexWrap: 'wrap', padding: '3px 0' }}>
      <label htmlFor={id} style={{ width: 132, color: 'var(--color-text-muted)', fontSize: 13 }}>{label}</label>
      {children}
    </div>
  );
}

function ChangeEmailForm({ currentEmail, refresh, toast }) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');

  const mutation = useMutation({
    mutationFn: changeEmail,
    onSuccess: () => {
      setEmail('');
      setPassword('');
      setError('');
      toast('Email updated. Other devices were signed out.', 'success');
      refresh();
    },
    onError: (err) => setError(credentialErrorMessage(err, 'Failed to update email.')),
  });

  const trimmed = email.trim();
  const canSave = trimmed !== '' && trimmed !== currentEmail && password !== '' && !mutation.isPending;

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (!canSave) return;
        setError('');
        mutation.mutate({ currentPassword: password, email: trimmed });
      }}
    >
      <h3 style={{ margin: '0 0 6px', fontSize: 13, color: 'var(--color-text)' }}>Change email</h3>
      <FormRow id="new-email" label="New email">
        <input id="new-email" type="email" value={email} onChange={(e) => setEmail(e.target.value)}
          autoComplete="email" disabled={mutation.isPending} style={{ ...inputStyle, flex: '1 1 240px' }} />
      </FormRow>
      <FormRow id="email-current-password" label="Current password">
        <input id="email-current-password" type="password" value={password}
          onChange={(e) => setPassword(e.target.value)} autoComplete="current-password"
          disabled={mutation.isPending} style={{ ...inputStyle, flex: '1 1 240px' }} />
        <button type="submit" disabled={!canSave} style={primaryButton(!canSave)}>
          {mutation.isPending ? 'Saving…' : 'Update email'}
        </button>
      </FormRow>
      {error && <InlineBanner color={'var(--color-error)'} bg="rgba(239,68,68,0.15)">{error}</InlineBanner>}
    </form>
  );
}

function ChangePasswordForm({ toast }) {
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState('');

  const mutation = useMutation({
    mutationFn: changePassword,
    onSuccess: () => {
      setCurrent('');
      setNext('');
      setConfirm('');
      setError('');
      toast('Password updated. Other devices were signed out.', 'success');
    },
    onError: (err) => setError(credentialErrorMessage(err, 'Failed to update password.')),
  });

  const mismatch = confirm !== '' && next !== confirm;
  const canSave = current !== '' && next !== '' && next === confirm && !mutation.isPending;

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (!canSave) return;
        setError('');
        mutation.mutate({ currentPassword: current, newPassword: next });
      }}
    >
      <h3 style={{ margin: '0 0 6px', fontSize: 13, color: 'var(--color-text)' }}>Change password</h3>
      <FormRow id="pw-current" label="Current password">
        <input id="pw-current" type="password" value={current} onChange={(e) => setCurrent(e.target.value)}
          autoComplete="current-password" disabled={mutation.isPending} style={{ ...inputStyle, flex: '1 1 240px' }} />
      </FormRow>
      <FormRow id="pw-new" label="New password">
        <input id="pw-new" type="password" value={next} onChange={(e) => setNext(e.target.value)}
          autoComplete="new-password" disabled={mutation.isPending} style={{ ...inputStyle, flex: '1 1 240px' }} />
      </FormRow>
      <FormRow id="pw-confirm" label="Confirm new password">
        <input id="pw-confirm" type="password" value={confirm} onChange={(e) => setConfirm(e.target.value)}
          autoComplete="new-password" disabled={mutation.isPending} style={{ ...inputStyle, flex: '1 1 240px' }} />
        <button type="submit" disabled={!canSave} style={primaryButton(!canSave)}>
          {mutation.isPending ? 'Saving…' : 'Update password'}
        </button>
      </FormRow>
      {mismatch && (
        <div style={{ marginLeft: 144, fontSize: 11, color: 'var(--color-error)' }}>Passwords do not match.</div>
      )}
      {error && <InlineBanner color={'var(--color-error)'} bg="rgba(239,68,68,0.15)">{error}</InlineBanner>}
    </form>
  );
}

function ExportSection({ toast }) {
  const [error, setError] = useState('');

  const mutation = useMutation({
    mutationFn: exportOrganizationData,
    onSuccess: ({ blob, filename }) => {
      downloadBlob(blob, filename);
      toast('Export downloaded.', 'success');
    },
    onError: (err) => setError(err.body || err.message || 'Failed to export data.'),
  });

  return (
    <Section title="Download My Data">
      <p style={{ marginTop: 0, marginBottom: 12, fontSize: 12, color: 'var(--color-text-mid)', lineHeight: '18px' }}>
        Generates a JSON file containing every record AxiaOps holds for your organization — members,
        cloud accounts (without secrets), audit log, scan history, and detected resources. Satisfies
        GDPR Art. 15 (access) and Art. 20 (portability).
      </p>
      <button
        type="button"
        onClick={() => { setError(''); mutation.mutate(); }}
        disabled={mutation.isPending}
        style={primaryButton(mutation.isPending)}
      >
        {mutation.isPending ? 'Preparing…' : 'Download My Data'}
      </button>
      {error && <InlineBanner color={'var(--color-error)'} bg="rgba(239,68,68,0.15)">{error}</InlineBanner>}
    </Section>
  );
}

function DeleteUserSection({ email, toast, onLogout }) {
  const ctrl = useDestructiveConfirm({
    target: email || '',
    mutationFn: deleteCurrentUser,
    successMessage: 'Your account has been deleted.',
    onSuccess: onLogout,
    toast,
    on409: (err) =>
      err.body ||
      'You are the sole owner of one or more organizations. Transfer ownership in Settings → Team, or delete the organization from Settings → Organization.',
  });

  return (
    <DangerSection
      title="Delete My Account"
      blurb="Permanently deletes your AxiaOps user. Your audit-log entries are anonymised across your organizations. This cannot be undone."
      buttonLabel="Delete My Account"
      onClick={ctrl.openModal}
      disabled={ctrl.target === ''}
      disabledHint="Email unavailable on your session — reload and try again."
    >
      <DestructiveConfirmModal
        ctrl={ctrl}
        title="Delete My Account?"
        warning="This permanently deletes your user. You will be signed out and your audit-log entries across your organizations will be anonymised. This cannot be undone."
        targetLabel="email"
        confirmLabel="Delete Account"
      />
    </DangerSection>
  );
}

function Section({ title, children }) {
  return (
    <section
      style={{
        border: `1px solid var(--color-border)`,
        borderRadius: 8,
        padding: 16,
        marginBottom: 16,
        backgroundColor: 'var(--color-surface)',
      }}
    >
      <h2 style={{ margin: 0, marginBottom: 12, fontSize: 14, fontWeight: 700, color: 'var(--color-text)' }}>{title}</h2>
      {children}
    </section>
  );
}

function Field({ label, value }) {
  return (
    <div style={{ display: 'flex', gap: 12, padding: '6px 0', fontSize: 13 }}>
      <div style={{ width: 96, color: 'var(--color-text-muted)' }}>{label}</div>
      <div style={{ color: 'var(--color-text)', fontWeight: 500, wordBreak: 'break-all' }}>{value}</div>
    </div>
  );
}

function InlineBanner({ children, color, bg }) {
  return (
    <div style={{ padding: '8px 12px', marginTop: 12, borderRadius: 6, color, backgroundColor: bg, fontSize: 12 }}>
      {children}
    </div>
  );
}

function primaryButton(disabled) {
  return {
    padding: '7px 14px',
    border: 'none',
    borderRadius: 6,
    backgroundColor: 'var(--color-accent)',
    color: 'var(--color-text-on-dark)',
    fontWeight: 600,
    fontSize: 13,
    cursor: disabled ? 'not-allowed' : 'pointer',
    opacity: disabled ? 0.55 : 1,
  };
}

