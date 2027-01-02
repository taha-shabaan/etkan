# Etkan

Etkan is a multi-tenant learning SaaS that equips independent teachers and multi-teacher academies with a private workspace to manage students, live sessions, communication, learning libraries, and game-based practice.

## Language

### People & Tenancy

**Platform Admin**:
An internal Etkan operator who manages Academies, configures SaaS Plans and quotas, curates the Platform Library, and maintains the enabled Subjects catalog.
_Avoid_: Superuser, System Owner, Root

**Academy**:
The private tenant workspace (accessed at its own subdomain) representing either a solo teacher or a multi-teacher teaching organization, owning its memberships, sessions, and learning records.
_Avoid_: Organization, Org, Institution, Platform, Workspace

**Academy Owner**:
The primary account holder who owns an Academy, manages its SaaS Subscription, and holds full administrative oversight over all teachers, students, chats, and records.
_Avoid_: Super Admin, Founder, Boss

**Academy Manager**:
An administrative staff member of an Academy whose Role grants operational permissions such as managing Teachers, Students, ClassGroups, schedules, or the Tuition Ledger.
_Avoid_: Admin, Moderator, Coordinator

**Role**:
A named authority profile within an Academy—either built-in or created as a Custom Role by the Academy Owner—that bundles a defined set of permissions; a member may hold multiple Roles.
_Avoid_: Access Level, Permission Group

**Teacher**:
A member of an Academy who conducts live sessions, assigns work, and tracks progress for their assigned students and ClassGroups only.
_Avoid_: Sheikh, Tutor, Instructor, Mentor

**Student**:
A learner enrolled in an Academy who attends live sessions, completes assignments, and plays learning games; may study with multiple Teachers and may be self-managed or overseen by a Guardian.
_Avoid_: Learner, Pupil, Kid

**Child Profile**:
A Student identity without an email address, linked to a Guardian and accessed via the Guardian's profile switcher or a simplified Username and PIN sign-in.
_Avoid_: Kid Account, Sub-account, Dependent

**Guardian**:
A parent or legal caretaker account linked to one or more child Student profiles to view schedules, track progress, manage tuition records, and observe or participate in Teacher communication.
_Avoid_: Parent, Family Account

### Teaching & Scheduling

**ClassGroup**:
A teaching roster within an Academy led by one Teacher for one Subject, holding between 1 student (1-on-1) and a configurable maximum of N students.
_Avoid_: Class, Cohort, Room, Booking

**Session**:
A single scheduled live occurrence of a ClassGroup with a time window, meeting link, and individual attendance status per enrolled Student.
_Avoid_: Booking, Lesson Slot, Call, Meeting

### Content & Communication

**Platform Library**:
The curated collection of books and articles maintained by Etkan and readable across all Academies.
_Avoid_: Global Docs, Public Store

**Academy Library**:
The private collection of books and articles owned by a single Academy, targetable by Subject and audience (Teachers only or all Academy members).
_Avoid_: Private Files, Uploads, Course Materials

**Announcement**:
A one-way broadcast message sent by an Academy administrator or Teacher to Students and Guardians.
_Avoid_: Notice, Broadcast, Blast

### Curriculum, Practice & Billing

**Subject**:
A teachable discipline enabled on the platform (launching with Quran and Arabic, extensible to any future discipline).
_Avoid_: Topic, Category, Department

**Recitation Log**:
A Quran-specific session progress record capturing New Memorization, Recent Review, Old Review, an evaluation rating, and Tajweed feedback.
_Avoid_: Hifz Sheet, Progress Card

**Mini-Game Template**:
A reusable, subject-agnostic interactive learning game format (Sequence Builder, Match & Pair, or Fill-in-the-Blank Quiz) populated with content from any Subject.
_Avoid_: Game Engine, Quiz Widget

**SaaS Plan**:
A platform-level tier configured by Platform Admin defining pricing and dynamic quotas (maximum Active Teachers, Active Students, and Storage), including the Free Solo tier.
_Avoid_: Package, Bundle, Tariff

**SaaS Subscription**:
The recurring SaaS Plan an Academy holds with Etkan for access to the platform.
_Avoid_: Tuition, Membership Fee

**Grace Period**:
The 7-day window following a missed or expired SaaS Subscription payment during which an Academy retains full access before entering Read-Only Soft-Lock.
_Avoid_: Overdue Window, Trial Extension

**Tuition Ledger**:
A manual payment record inside an Academy tracking what each Student or Guardian owes and has paid externally to that Academy (either monthly or via Session Packs).
_Avoid_: Invoice, Checkout, Subscription

**Session Pack**:
A prepaid count of live Sessions recorded in an Academy's Tuition Ledger that decrements as a Student's attendance is marked.
_Avoid_: Credits, Bundle, Wallet
