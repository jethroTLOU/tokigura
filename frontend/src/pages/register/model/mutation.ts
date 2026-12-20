import { useMutation } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

import { register } from '@/entities/session';

import { normalizeApiError } from '@/shared/api';

export function useRegisterMutation() {
  const navigate = useNavigate();
  const { t } = useTranslation('auth');

  return useMutation({
    mutationFn: register,
    onSuccess: () => {
      navigate({ to: '/login' });
      toast.success(t('register.success'));
    },
    onError: (error) => {
      const apiError = normalizeApiError(error);
      console.error(apiError);
      toast.error(t('register.error'));
    },
  });
}
