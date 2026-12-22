import {
  type Icon,
  IconBook2,
  IconBooks,
  IconChevronRight,
  IconDashboard,
  IconDeviceGamepad2,
  IconDeviceTv,
  IconFeather,
  IconInnerShadowTop,
  IconLayoutBoard,
  IconMovie,
  IconPalette,
  IconPlayerPlay,
  IconSparkles,
} from '@tabler/icons-react';
import { Link } from '@tanstack/react-router';
import * as React from 'react';

import { APP_NAME } from '@/shared/config';
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
} from '@/shared/ui/sidebar';

import { NavUser } from './NavUser';

interface SidebarSubItem {
  id: string;
  title: string;
  icon: Icon;
}

interface SidebarSection {
  id: string;
  title: string;
  icon: Icon;
  children?: SidebarSubItem[];
}

const DEFAULT_LIBRARY_SECTIONS: SidebarSection[] = [
  {
    id: 'media',
    title: 'Media',
    icon: IconPlayerPlay,
    children: [
      { id: 'movies', title: 'Movies', icon: IconMovie },
      { id: 'series', title: 'Series', icon: IconDeviceTv },
      { id: 'anime', title: 'Anime', icon: IconSparkles },
      { id: 'cartoons', title: 'Cartoons', icon: IconPalette },
    ],
  },
  {
    id: 'books',
    title: 'Books',
    icon: IconBooks,
    children: [
      { id: 'general', title: 'General', icon: IconBook2 },
      { id: 'ranobe', title: 'Ranobe', icon: IconFeather },
      { id: 'manga', title: 'Manga', icon: IconLayoutBoard },
    ],
  },
  {
    id: 'games',
    title: 'Games',
    icon: IconDeviceGamepad2,
  },
];

export function AppSidebar({ ...props }: React.ComponentProps<typeof Sidebar>) {
  const [openSections, setOpenSections] = React.useState<Record<string, boolean>>(() =>
    Object.fromEntries(
      DEFAULT_LIBRARY_SECTIONS.filter((section) => section.children?.length).map((section) => [
        section.id,
        true,
      ]),
    ),
  );

  const toggleSection = (id: string) => {
    setOpenSections((prev) => ({ ...prev, [id]: !prev[id] }));
  };

  return (
    <Sidebar collapsible="offcanvas" {...props}>
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton asChild className="data-[slot=sidebar-menu-button]:p-1.5!">
              <Link to="/">
                <IconInnerShadowTop className="size-5!" />
                <span className="text-base font-semibold">{APP_NAME}</span>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem>
                <SidebarMenuButton asChild isActive tooltip="Dashboard">
                  <Link to="/">
                    <IconDashboard />
                    <span>Dashboard</span>
                  </Link>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>

        <SidebarGroup className="group-data-[collapsible=icon]:hidden">
          <SidebarGroupLabel>Library</SidebarGroupLabel>
          <SidebarGroupContent>
            <SidebarMenu>
              {DEFAULT_LIBRARY_SECTIONS.map((section) => {
                const hasChildren = Boolean(section.children?.length);
                const isOpen = openSections[section.id] ?? false;

                if (!hasChildren) {
                  return (
                    <SidebarMenuItem key={section.id}>
                      <SidebarMenuButton tooltip={section.title}>
                        <section.icon />
                        <span>{section.title}</span>
                      </SidebarMenuButton>
                    </SidebarMenuItem>
                  );
                }

                return (
                  <SidebarMenuItem key={section.id}>
                    <SidebarMenuButton
                      tooltip={section.title}
                      onClick={() => toggleSection(section.id)}
                      aria-expanded={isOpen}
                    >
                      <section.icon />
                      <span>{section.title}</span>
                      <IconChevronRight
                        className={`ml-auto size-4 transition-transform duration-200 ${isOpen ? 'rotate-90' : ''}`}
                      />
                    </SidebarMenuButton>
                    {isOpen && section.children ? (
                      <SidebarMenuSub>
                        {section.children.map((item) => (
                          <SidebarMenuSubItem key={item.id}>
                            <SidebarMenuSubButton asChild>
                              <button type="button" className="w-full">
                                <item.icon />
                                <span>{item.title}</span>
                              </button>
                            </SidebarMenuSubButton>
                          </SidebarMenuSubItem>
                        ))}
                      </SidebarMenuSub>
                    ) : null}
                  </SidebarMenuItem>
                );
              })}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>
      <SidebarFooter>
        <NavUser />
      </SidebarFooter>
    </Sidebar>
  );
}
