import { useMutation, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

import { normalizeApiError } from '@/shared/api';

import { sessionQueries } from '../api/queries';
import { logout, logoutAll } from '../api/requests';
import type { Session } from './schema';

export function useSession(): Session {
  const { data: session } = useSuspenseQuery(sessionQueries.me());
  if (!session) {
    throw new Error('useSession must be used within an authenticated route');
  }
  return session;
}

export function useLogoutMutation() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const { t } = useTranslation('common');

  return useMutation({
    mutationFn: logout,
    onSettled: () => {
      queryClient.clear();
      queryClient.setQueryData(sessionQueries.me().queryKey, null);
      void navigate({ to: '/login', replace: true });
      toast.success(t('logout.success'));
    },
  });
}

export function useLogoutAllMutation() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const { t } = useTranslation('common');

  return useMutation({
    mutationFn: logoutAll,
    onSuccess: () => {
      queryClient.clear();
      queryClient.setQueryData(sessionQueries.me().queryKey, null);
      void navigate({ to: '/login', replace: true });
      toast.success(t('logoutAll.success'));
    },
    onError: (error) => {
      console.error(normalizeApiError(error));
      toast.error(t('logoutAll.error'));
    },
  });
}
