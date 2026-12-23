import type { Timestamp } from '@angular/fire/firestore';

export type Role = 'superadmin' | 'owner' | 'kasir';
export type CafeStatus = 'Active' | 'Pending Payment' | 'Suspended' | 'Expired';
export type TableStatus = 'kosong' | 'menunggu_pembayaran' | 'terisi' | 'selesai';
export type OrderStatus = 'menunggu_pembayaran' | 'diproses' | 'selesai' | 'batal';
export type PaymentMethod = 'qris' | 'tunai' | 'debit' | 'online' | 'split';

export interface BankAccount {
  bank_name: string;
  account_number: string;
  account_name: string;
}

export interface Plan {
  id: string;
  name: string;
  price: number;
  duration_months: number;
}

export interface PaymentSettings {
  bank: BankAccount;
  qris_payload: string;
  plans: Plan[];
}

export interface AppUser {
  uid: string;
  email: string;
  name: string;
  role: Role;
  denied?: string[];
  cafe_id: string;
  active: boolean;
  created_at: Timestamp;
}

export interface Cafe {
  id: string;
  name: string;
  owner_uid: string;
  address: string;
  logo_url: string;
  receipt_footer: string;
  tax_percent?: number;
  service_percent?: number;
  online_enabled?: boolean;
  kitchen_disabled?: boolean;
  receipt_width?: number;
  wifi_ssid?: string;
  work_start?: string;
  work_end?: string;
  radius?: number;
  wifi_password?: string;
  gofood_fee?: number;
  grabfood_fee?: number;
  shopeefood_fee?: number;
  bank: BankAccount;
  qris_payload: string;
  status: CafeStatus;
  plan_id: string;
  subscription_start_date: Timestamp;
  subscription_end_date: Timestamp;
  created_at: Timestamp;
}

export interface Subscription {
  id: string;
  cafe_id: string;
  plan: Plan;
  proof_url: string;
  status: 'pending' | 'approved' | 'rejected';
  note: string;
  created_at: Timestamp;
  verified_at: Timestamp | null;
}

export interface CafeTable {
  id: string;
  cafe_id: string;
  number: string;
  status: TableStatus;
  current_order_id: string;
}

export interface MenuItem {
  id: string;
  cafe_id: string;
  name: string;
  category: string;
  price: number;
  photo_url: string;
  available: boolean;
  track_stock?: boolean;
  stock?: number;
  min_stock?: number;
  unit?: string;
  sku?: string;
  units?: { name: string; factor: number; price: number }[];
  subcategory?: string;
  track_serial?: boolean;
  description?: string;
  variants?: { name: string; price_delta: number }[];
  bundle?: { menu_id: string; qty: number }[];
}

export interface OrderItem {
  menu_id: string;
  name: string;
  price: number;
  qty: number;
  note: string;
}

export interface Order {
  customer_name?: string;
  contact?: string;
  channel?: string;
  channel_ref?: string;
  id: string;
  cafe_id: string;
  table_number: string;
  items: OrderItem[];
  total: number;
  payment_method: PaymentMethod;
  payment_status: 'unpaid' | 'paid' | 'refunded';
  status: OrderStatus;
  source: 'qr' | 'kasir';
  created_at: Timestamp;
  paid_at: Timestamp | null;
}
