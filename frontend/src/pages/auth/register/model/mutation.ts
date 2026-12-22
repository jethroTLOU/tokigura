import { useMutation } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

import { register } from '@/entities/session';

import { normalizeApiError } from '@/shared/api';

export function getRegisterErrorMessage(error: unknown, t: TFunction<'auth'>): string {
  const apiError = normalizeApiError(error);
  switch (apiError.code) {
    case 'USER_ALREADY_EXISTS':
      return t('errors.userAlreadyExists');
    case 'RATE_LIMIT_EXCEEDED':
      return t('errors.rateLimited');
    case 'VALIDATION_FAILED':
      return t('errors.validationFailed');
    case 'NETWORK_ERROR':
    case 'TIMEOUT_ERROR':
      return t('errors.network');
    default:
      return t('register.error');
  }
}

export function useRegisterMutation() {
  const navigate = useNavigate();
  const { t } = useTranslation('auth');

  return useMutation({
    mutationFn: register,
    onSuccess: async () => {
      await navigate({ to: '/login', search: (prev) => prev });
      toast.success(t('register.success'));
    },
    onError: (error) => {
      toast.error(getRegisterErrorMessage(error, t));
    },
  });
}
