// Íconos de Material Symbols traducidos a Lucide. El hub pone un nombre de
// Material cuando un servicio, una tarjeta de Hardware o un aviso no tiene
// logo (deployed_code, stacks, hard_drive…), y un icon: declarado puede ser
// uno de esos nombres (shield, router). La interfaz dibuja con Lucide: acá
// están los del hub y los más comunes en un servidor casero. Un nombre que
// no está deja las iniciales (Sigla).
import type { Component } from "svelte";
import Activity from "@lucide/svelte/icons/activity";
import Archive from "@lucide/svelte/icons/archive";
import ArrowLeftRight from "@lucide/svelte/icons/arrow-left-right";
import Bell from "@lucide/svelte/icons/bell";
import BookOpen from "@lucide/svelte/icons/book-open";
import Bookmark from "@lucide/svelte/icons/bookmark";
import Bot from "@lucide/svelte/icons/bot";
import Calendar from "@lucide/svelte/icons/calendar";
import Camera from "@lucide/svelte/icons/camera";
import ChartLine from "@lucide/svelte/icons/chart-line";
import Clapperboard from "@lucide/svelte/icons/clapperboard";
import Clock from "@lucide/svelte/icons/clock";
import Cloud from "@lucide/svelte/icons/cloud";
import CloudCog from "@lucide/svelte/icons/cloud-cog";
import CloudOff from "@lucide/svelte/icons/cloud-off";
import CloudUpload from "@lucide/svelte/icons/cloud-upload";
import Code from "@lucide/svelte/icons/code";
import Database from "@lucide/svelte/icons/database";
import Download from "@lucide/svelte/icons/download";
import Dumbbell from "@lucide/svelte/icons/dumbbell";
import FileText from "@lucide/svelte/icons/file-text";
import Film from "@lucide/svelte/icons/film";
import Folder from "@lucide/svelte/icons/folder";
import FolderOpen from "@lucide/svelte/icons/folder-open";
import Gamepad2 from "@lucide/svelte/icons/gamepad-2";
import Gauge from "@lucide/svelte/icons/gauge";
import Globe from "@lucide/svelte/icons/globe";
import GlobeLock from "@lucide/svelte/icons/globe-lock";
import HardDrive from "@lucide/svelte/icons/hard-drive";
import Headphones from "@lucide/svelte/icons/headphones";
import HeartPulse from "@lucide/svelte/icons/heart-pulse";
import House from "@lucide/svelte/icons/house";
import Image from "@lucide/svelte/icons/image";
import Images from "@lucide/svelte/icons/images";
import Key from "@lucide/svelte/icons/key";
import Landmark from "@lucide/svelte/icons/landmark";
import Layers from "@lucide/svelte/icons/layers";
import LayoutDashboard from "@lucide/svelte/icons/layout-dashboard";
import Lightbulb from "@lucide/svelte/icons/lightbulb";
import ListChecks from "@lucide/svelte/icons/list-checks";
import Lock from "@lucide/svelte/icons/lock";
import Mail from "@lucide/svelte/icons/mail";
import Map from "@lucide/svelte/icons/map";
import MemoryStick from "@lucide/svelte/icons/memory-stick";
import MessageSquare from "@lucide/svelte/icons/message-square";
import AppWindow from "@lucide/svelte/icons/app-window";
import Monitor from "@lucide/svelte/icons/monitor";
import Disc3 from "@lucide/svelte/icons/disc-3";
import Network from "@lucide/svelte/icons/network";
import Notebook from "@lucide/svelte/icons/notebook";
import Package from "@lucide/svelte/icons/package";
import Phone from "@lucide/svelte/icons/phone";
import MicVocal from "@lucide/svelte/icons/mic-vocal";
import Printer from "@lucide/svelte/icons/printer";
import Radio from "@lucide/svelte/icons/radio";
import Receipt from "@lucide/svelte/icons/receipt";
import RefreshCw from "@lucide/svelte/icons/refresh-cw";
import Router from "@lucide/svelte/icons/router";
import Rss from "@lucide/svelte/icons/rss";
import Search from "@lucide/svelte/icons/search";
import Server from "@lucide/svelte/icons/server";
import Settings from "@lucide/svelte/icons/settings";
import Share2 from "@lucide/svelte/icons/share-2";
import Shield from "@lucide/svelte/icons/shield";
import ShieldCheck from "@lucide/svelte/icons/shield-check";
import ShoppingCart from "@lucide/svelte/icons/shopping-cart";
import Terminal from "@lucide/svelte/icons/terminal";
import Thermometer from "@lucide/svelte/icons/thermometer";
import Tv from "@lucide/svelte/icons/tv";
import User from "@lucide/svelte/icons/user";
import Users from "@lucide/svelte/icons/users";
import Utensils from "@lucide/svelte/icons/utensils";
import Video from "@lucide/svelte/icons/video";
import Wifi from "@lucide/svelte/icons/wifi";
import Zap from "@lucide/svelte/icons/zap";

// simbolos: nombre de Material → ícono de Lucide. delHub marca los que
// pone el propio hub, que tienen que estar todos.
export const simbolos: Record<string, Component> = {
  deployed_code: Package,
  stacks: Layers,
  settings: Settings,
  schedule: Clock,
  inventory_2: Archive,
  web_asset: AppWindow,
  computer: Monitor,
  public: Globe,
  folder_open: FolderOpen,
  hard_drive: HardDrive,
  memory_alt: MemoryStick,
  thermostat: Thermometer,
  cloud_off: CloudOff,
  monitor_heart: HeartPulse,
  speed: Gauge,
  swap_horiz: ArrowLeftRight,
  smart_toy: Bot,
  sync: RefreshCw,
  movie: Film,
  live_tv: Tv,
  theaters: Clapperboard,
  download: Download,
  videocam: Video,
  shield: Shield,
  vpn_lock: GlobeLock,
  router: Router,
  code: Code,
  backup: CloudUpload,
  home: House,
  dns: Server,
  storage: Database,
  database: Database,
  cloud: Cloud,
  lock: Lock,
  key: Key,
  security: ShieldCheck,
  notifications: Bell,
  mail: Mail,
  chat: MessageSquare,
  calendar_month: Calendar,
  photo_library: Images,
  image: Image,
  photo_camera: Camera,
  music_note: Disc3,
  headphones: Headphones,
  book: BookOpen,
  menu_book: BookOpen,
  description: FileText,
  analytics: ChartLine,
  monitoring: Activity,
  terminal: Terminal,
  hub: Network,
  lan: Network,
  wifi: Wifi,
  print: Printer,
  lightbulb: Lightbulb,
  sensors: Radio,
  bolt: Zap,
  search: Search,
  rss_feed: Rss,
  bookmark: Bookmark,
  shopping_cart: ShoppingCart,
  account_balance: Landmark,
  fitness_center: Dumbbell,
  restaurant: Utensils,
  task_alt: ListChecks,
  note: Notebook,
  web: AppWindow,
  language: Globe,
  dashboard: LayoutDashboard,
  cloud_sync: CloudCog,
  folder: Folder,
  share: Share2,
  person: User,
  group: Users,
  gamepad: Gamepad2,
  sports_esports: Gamepad2,
  podcasts: MicVocal,
  radio: Radio,
  map: Map,
  phone: Phone,
  receipt: Receipt,
};

export const delHub: readonly string[] = ["deployed_code", "stacks", "settings", "schedule", "web_asset", "public", "folder_open", "hard_drive", "memory_alt", "thermostat", "cloud_off", "monitor_heart", "speed", "swap_horiz", "smart_toy"];

// simbolo devuelve el ícono de Lucide de un nombre de Material, o null.
export function simbolo(nombre: string | null | undefined): Component | null {
  return (nombre && Object.hasOwn(simbolos, nombre) && simbolos[nombre]) || null;
}
