import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

import { login, sessionQueries } from '@/entities/session';

import { normalizeApiError } from '@/shared/api';

export function getLoginErrorMessage(error: unknown, t: TFunction<'auth'>): string {
  const apiError = normalizeApiError(error);
  switch (apiError.code) {
    case 'AUTH_INVALID_CREDENTIALS':
      return t('errors.invalidCredentials');
    case 'RATE_LIMIT_EXCEEDED':
      return t('errors.rateLimited');
    case 'NETWORK_ERROR':
    case 'TIMEOUT_ERROR':
      return t('errors.network');
    default:
      return t('login.error');
  }
}

export function useLoginMutation(redirectTo = '/') {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const { t } = useTranslation('auth');

  return useMutation({
    mutationFn: login,
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: sessionQueries.all() });
      await navigate({ to: redirectTo, replace: true });
      toast.success(t('login.success'));
    },
    onError: (error) => {
      toast.error(getLoginErrorMessage(error, t));
    },
  });
}
