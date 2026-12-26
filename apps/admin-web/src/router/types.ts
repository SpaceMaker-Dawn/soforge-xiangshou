export interface RouteMeta {
  title: string;
  description?: string;
  publicOnly?: boolean;
  requiresAuth?: boolean;
  menuGroup?: string;
  menuLabel?: string;
  /** When present, only these management role codes may open the route / see the menu. */
  roles?: string[];
}

export interface RouteHandle {
  meta: RouteMeta;
}
