import { useForm } from '@tanstack/react-form';
import { Link } from '@tanstack/react-router';
import { EyeIcon, EyeOffIcon, Loader2Icon } from 'lucide-react';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { Button } from '@/shared/ui/button';
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from '@/shared/ui/field';
import { Input } from '@/shared/ui/input';

import { getLoginErrorMessage, useLoginMutation } from '../model/mutation';
import { createLoginSchema, type Login } from '../model/schema';

interface LoginPageProps {
  redirectTo?: string;
}

export function LoginPage({ redirectTo = '/' }: LoginPageProps) {
  const mutation = useLoginMutation(redirectTo);
  const { t } = useTranslation('auth');
  const schema = useMemo(() => createLoginSchema(t), [t]);
  const [showPassword, setShowPassword] = useState(false);

  const form = useForm({
    defaultValues: {
      username: '',
      password: '',
    } satisfies Login,
    validators: { onChange: schema },
    onSubmit: async ({ value }) => {
      try {
        await mutation.mutateAsync({
          username: value.username.trim(),
          password: value.password,
        });
      } catch {
        // Error state is rendered inline and toasted in useLoginMutation.
      }
    },
  });

  return (
    <form
      id="login"
      className="flex flex-col gap-6"
      onSubmit={(e) => {
        e.preventDefault();
        void form.handleSubmit();
      }}
    >
      <FieldGroup>
        <div className="flex flex-col items-center gap-1 text-center">
          <h1 className="text-2xl font-bold">{t('login.title')}</h1>
          <p className="text-muted-foreground text-sm text-balance">{t('login.description')}</p>
        </div>

        {mutation.error ? (
          <div
            role="alert"
            className="border-destructive/30 bg-destructive/10 text-destructive rounded-lg border px-3 py-2 text-sm"
          >
            {getLoginErrorMessage(mutation.error, t)}
          </div>
        ) : null}

        <form.Field name="username">
          {(field) => {
            const isInvalid = field.state.meta.isTouched && !field.state.meta.isValid;
            return (
              <Field data-invalid={isInvalid}>
                <FieldLabel htmlFor={field.name}>{t('login.fields.username.label')}</FieldLabel>
                <Input
                  id={field.name}
                  name={field.name}
                  value={field.state.value}
                  onBlur={field.handleBlur}
                  onChange={(e) => field.handleChange(e.target.value)}
                  aria-invalid={isInvalid}
                  autoComplete="username"
                />
                <FieldError errors={field.state.meta.errors} className="text-xs" />
              </Field>
            );
          }}
        </form.Field>

        <form.Field name="password">
          {(field) => {
            const isInvalid = field.state.meta.isTouched && !field.state.meta.isValid;
            return (
              <Field data-invalid={isInvalid}>
                <FieldLabel htmlFor={field.name}>{t('login.fields.password.label')}</FieldLabel>
                <div className="relative">
                  <Input
                    id={field.name}
                    name={field.name}
                    type={showPassword ? 'text' : 'password'}
                    value={field.state.value}
                    onBlur={field.handleBlur}
                    onChange={(e) => field.handleChange(e.target.value)}
                    aria-invalid={isInvalid}
                    autoComplete="current-password"
                    className="pr-9"
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    onClick={() => setShowPassword((prev) => !prev)}
                    aria-label={showPassword ? t('passwordToggle.hide') : t('passwordToggle.show')}
                    className="text-muted-foreground hover:text-foreground absolute top-1/2 right-0.5 -translate-y-1/2"
                  >
                    {showPassword ? <EyeOffIcon /> : <EyeIcon />}
                  </Button>
                </div>
                <FieldError errors={field.state.meta.errors} className="text-xs" />
              </Field>
            );
          }}
        </form.Field>

        <Field>
          <Button type="submit" disabled={mutation.isPending}>
            {mutation.isPending ? <Loader2Icon className="animate-spin" /> : null}
            {t('login.submit_btn')}
          </Button>
        </Field>
        <Field>
          <FieldDescription className="px-6 text-center">
            {t('login.footer.text')}{' '}
            <Link to="/register" search={(prev) => ({ ...prev })}>
              {t('login.footer.link')}
            </Link>
          </FieldDescription>
        </Field>
      </FieldGroup>
    </form>
  );
}
