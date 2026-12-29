package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Roles
const (
	RoleAdmin   = "admin"
	RoleManager = "manager"
	RoleEditor  = "editor"
	RoleFan     = "fan"
)

type User struct {
	ID           uuid.UUID  `json:"id"`
	Email        string     `json:"email"`
	PasswordHash string     `json:"-"`
	FullName     string     `json:"full_name"`
	Role         string     `json:"role"`
	IsActive     bool       `json:"is_active"`
	LastLoginAt  *time.Time `json:"last_login_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type RefreshToken struct {
	ID        uuid.UUID  `json:"id"`
	UserID    uuid.UUID  `json:"user_id"`
	FamilyID  uuid.UUID  `json:"family_id"`
	TokenHash string     `json:"-"`
	UserAgent string     `json:"user_agent"`
	IPAddress string     `json:"ip_address"`
	ExpiresAt time.Time  `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

// Discography
type Release struct {
	ID             uuid.UUID       `json:"id"`
	Slug           string          `json:"slug"`
	Title          string          `json:"title"`
	ReleaseType    string          `json:"release_type"`
	ReleaseDate    string          `json:"release_date"` // YYYY-MM-DD
	CoverArtURL    string          `json:"cover_art_url"`
	Description    string          `json:"description"`
	RecordLabel    string          `json:"record_label"`
	UPC            string          `json:"upc"`
	StreamingLinks json.RawMessage `json:"streaming_links"`
	Credits        json.RawMessage `json:"credits"`
	IsFeatured     bool            `json:"is_featured"`
	IsPublished    bool            `json:"is_published"`
	Tracks         []Track         `json:"tracks,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

type Track struct {
	ID              uuid.UUID       `json:"id"`
	ReleaseID       uuid.UUID       `json:"release_id"`
	TrackNumber     int             `json:"track_number"`
	Title           string          `json:"title"`
	DurationSeconds int             `json:"duration_seconds"`
	ISRC            string          `json:"isrc"`
	Explicit        bool            `json:"explicit"`
	PreviewAudioURL string          `json:"preview_audio_url"`
	Lyrics          string          `json:"lyrics"`
	FeaturedArtists []string        `json:"featured_artists"`
	StreamingLinks  json.RawMessage `json:"streaming_links"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

// Events & Tour Dates
type Event struct {
	ID           uuid.UUID  `json:"id"`
	Slug         string     `json:"slug"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	VenueName    string     `json:"venue_name"`
	VenueAddress string     `json:"venue_address"`
	City         string     `json:"city"`
	Country      string     `json:"country"`
	EventDate    time.Time  `json:"event_date"`
	DoorsOpenAt  *time.Time `json:"doors_open_at,omitempty"`
	TicketURL    string     `json:"ticket_url"`
	VIPTicketURL string     `json:"vip_ticket_url"`
	PosterURL    string     `json:"poster_url"`
	Status       string     `json:"status"`
	IsFeatured   bool       `json:"is_featured"`
	IsPublished  bool       `json:"is_published"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// Bookings & Management Inquiries
type Booking struct {
	ID            uuid.UUID  `json:"id"`
	ReferenceCode string     `json:"reference_code"`
	InquiryType   string     `json:"inquiry_type"`
	FullName      string     `json:"full_name"`
	Email         string     `json:"email"`
	Phone         string     `json:"phone"`
	Organization  string     `json:"organization"`
	EventDate     *string    `json:"event_date,omitempty"` // YYYY-MM-DD
	EventLocation string     `json:"event_location"`
	BudgetRange   string     `json:"budget_range"`
	Message       string     `json:"message"`
	Status        string     `json:"status"`
	InternalNotes string     `json:"internal_notes,omitempty"`
	AssignedTo    *uuid.UUID `json:"assigned_to,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// Fan Club & Newsletter
type Subscriber struct {
	ID               uuid.UUID  `json:"id"`
	Email            string     `json:"email"`
	FullName         string     `json:"full_name"`
	Tier             string     `json:"tier"`
	Status           string     `json:"status"`
	Source           string     `json:"source"`
	Country          string     `json:"country"`
	Tags             []string   `json:"tags"`
	UnsubscribeToken string     `json:"-"`
	SubscribedAt     time.Time  `json:"subscribed_at"`
	UnsubscribedAt   *time.Time `json:"unsubscribed_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type Announcement struct {
	ID           uuid.UUID  `json:"id"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`
	AudienceTier string     `json:"audience_tier"`
	IsExclusive  bool       `json:"is_exclusive"`
	MediaURL     string     `json:"media_url"`
	PublishedAt  *time.Time `json:"published_at,omitempty"`
	CreatedBy    *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// Merch Store & Orders
type Product struct {
	ID             uuid.UUID       `json:"id"`
	Slug           string          `json:"slug"`
	Title          string          `json:"title"`
	Description    string          `json:"description"`
	Category       string          `json:"category"`
	PriceCents     int64           `json:"price_cents"`
	Currency       string          `json:"currency"`
	InventoryCount int             `json:"inventory_count"`
	Images         json.RawMessage `json:"images"`
	Variants       json.RawMessage `json:"variants"`
	IsFeatured     bool            `json:"is_featured"`
	IsActive       bool            `json:"is_active"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

type Order struct {
	ID              uuid.UUID       `json:"id"`
	OrderNumber     string          `json:"order_number"`
	CustomerEmail   string          `json:"customer_email"`
	CustomerName    string          `json:"customer_name"`
	ShippingAddress json.RawMessage `json:"shipping_address"`
	SubtotalCents   int64           `json:"subtotal_cents"`
	ShippingCents   int64           `json:"shipping_cents"`
	TotalCents      int64           `json:"total_cents"`
	Currency        string          `json:"currency"`
	PaymentProvider string          `json:"payment_provider"`
	PaymentIntentID string          `json:"payment_intent_id"`
	TrackingNumber  string          `json:"tracking_number"`
	Status          string          `json:"status"`
	Items           []OrderItem     `json:"items,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type OrderItem struct {
	ID             uuid.UUID  `json:"id"`
	OrderID        uuid.UUID  `json:"order_id"`
	ProductID      *uuid.UUID `json:"product_id,omitempty"`
	ProductTitle   string     `json:"product_title"`
	VariantLabel   string     `json:"variant_label"`
	Quantity       int        `json:"quantity"`
	UnitPriceCents int64      `json:"unit_price_cents"`
	CreatedAt      time.Time  `json:"created_at"`
}

// EPK & Media Gallery
type ArtistProfile struct {
	ID              uuid.UUID       `json:"id"`
	StageName       string          `json:"stage_name"`
	Tagline         string          `json:"tagline"`
	BioShort        string          `json:"bio_short"`
	BioLong         string          `json:"bio_long"`
	Genres          []string        `json:"genres"`
	Location        string          `json:"location"`
	BookingEmail    string          `json:"booking_email"`
	ManagementEmail string          `json:"management_email"`
	PressEmail      string          `json:"press_email"`
	HeroImageURL    string          `json:"hero_image_url"`
	EPKPdfURL       string          `json:"epk_pdf_url"`
	SocialLinks     json.RawMessage `json:"social_links"`
	PressQuotes     json.RawMessage `json:"press_quotes"`
	Achievements    json.RawMessage `json:"achievements"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type MediaAsset struct {
	ID           uuid.UUID       `json:"id"`
	AssetType    string          `json:"asset_type"`
	Title        string          `json:"title"`
	Caption      string          `json:"caption"`
	URL          string          `json:"url"`
	ThumbnailURL string          `json:"thumbnail_url"`
	StorageKey   string          `json:"storage_key"`
	MimeType     string          `json:"mime_type"`
	SizeBytes    int64           `json:"size_bytes"`
	SortOrder    int             `json:"sort_order"`
	IsFeatured   bool            `json:"is_featured"`
	IsEPK        bool            `json:"is_epk"`
	Metadata     json.RawMessage `json:"metadata"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type AuditLog struct {
	ID           uuid.UUID       `json:"id"`
	ActorID      *uuid.UUID      `json:"actor_id,omitempty"`
	ActorEmail   string          `json:"actor_email"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resource_type"`
	ResourceID   string          `json:"resource_id"`
	IPAddress    string          `json:"ip_address"`
	Details      json.RawMessage `json:"details"`
	CreatedAt    time.Time       `json:"created_at"`
}

type AnalyticsEvent struct {
	ID           uuid.UUID `json:"id"`
	EventType    string    `json:"event_type"`
	ResourceType string    `json:"resource_type"`
	ResourceID   string    `json:"resource_id"`
	Platform     string    `json:"platform"`
	Country      string    `json:"country"`
	Referrer     string    `json:"referrer"`
	IPHash       string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

type DashboardStats struct {
	PublishedReleases   int64            `json:"published_releases"`
	UpcomingEvents      int64            `json:"upcoming_events"`
	NewBookings         int64            `json:"new_bookings"`
	ActiveSubscribers   int64            `json:"active_subscribers"`
	PaidOrdersCount     int64            `json:"paid_orders_count"`
	TotalRevenueCents   int64            `json:"total_revenue_cents"`
	EventsLast30Days    map[string]int64 `json:"events_last_30_days"`
}
