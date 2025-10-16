package rtsp_protocol

// RTSP Methods
const (
	MethodDESCRIBE   = "DESCRIBE"
	MethodANNOUNCE   = "ANNOUNCE"
	MethodGET_PARAMETER = "GET_PARAMETER"
	MethodOPTIONS    = "OPTIONS"
	MethodPAUSE      = "PAUSE"
	MethodPLAY       = "PLAY"
	MethodRECORD     = "RECORD"
	MethodREDIRECT   = "REDIRECT"
	MethodSETUP      = "SETUP"
	MethodSET_PARAMETER = "SET_PARAMETER"
	MethodTEARDOWN   = "TEARDOWN"
)

// RTSP Status Codes
const (
	StatusContinue           = 100
	StatusOK                 = 200
	StatusCreated            = 201
	StatusLowOnStorageSpace  = 250
	StatusMultipleChoices    = 300
	StatusMovedPermanently   = 301
	StatusFound              = 302
	StatusSeeOther           = 303
	StatusNotModified        = 304
	StatusUseProxy           = 305
	StatusBadRequest         = 400
	StatusUnauthorized       = 401
	StatusPaymentRequired    = 402
	StatusForbidden          = 403
	StatusNotFound           = 404
	StatusMethodNotAllowed   = 405
	StatusNotAcceptable      = 406
	StatusProxyAuthRequired  = 407
	StatusRequestTimeout     = 408
	StatusConflict           = 409
	StatusGone               = 410
	StatusLengthRequired     = 411
	StatusPreconditionFailed = 412
	StatusRequestEntityTooLarge = 413
	StatusRequestURITooLong  = 414
	StatusUnsupportedMediaType = 415
	StatusBadExtension       = 420
	StatusInvalidParameter   = 451
	StatusNotEnoughBandwidth = 453
	StatusSessionNotFound    = 454
	StatusMethodNotValidInThisState = 455
	StatusHeaderFieldNotValidForResource = 456
	StatusInvalidRange       = 457
	StatusParameterIsReadOnly = 458
	StatusAggregateOperationNotAllowed = 459
	StatusOnlyAggregateOperationAllowed = 460
	StatusUnsupportedTransport = 461
	StatusDestinationUnreachable = 462
	StatusInternalServerError = 500
	StatusNotImplemented     = 501
	StatusBadGateway         = 502
	StatusServiceUnavailable = 503
	StatusGatewayTimeout     = 504
	StatusRTSPVersionNotSupported = 505
)

// RTSP Header Names
const (
	HeaderAccept              = "Accept"
	HeaderAcceptEncoding      = "Accept-Encoding"
	HeaderAcceptLanguage      = "Accept-Language"
	HeaderAllow               = "Allow"
	HeaderAuthorization       = "Authorization"
	HeaderBandwidth           = "Bandwidth"
	HeaderBlocksize           = "Blocksize"
	HeaderCacheControl        = "Cache-Control"
	HeaderConference          = "Conference"
	HeaderConnection          = "Connection"
	HeaderContentBase         = "Content-Base"
	HeaderContentEncoding     = "Content-Encoding"
	HeaderContentLanguage     = "Content-Language"
	HeaderContentLength       = "Content-Length"
	HeaderContentType         = "Content-Type"
	HeaderCSeq                = "CSeq"
	HeaderDate                = "Date"
	HeaderExpires             = "Expires"
	HeaderFrom                = "From"
	HeaderIfModifiedSince     = "If-Modified-Since"
	HeaderLastModified        = "Last-Modified"
	HeaderProxyAuthenticate   = "Proxy-Authenticate"
	HeaderProxyAuthorization  = "Proxy-Authorization"
	HeaderPublic              = "Public"
	HeaderRange               = "Range"
	HeaderReferer             = "Referer"
	HeaderRequire             = "Require"
	HeaderRetryAfter          = "Retry-After"
	HeaderRTPInfo             = "RTP-Info"
	HeaderScale               = "Scale"
	HeaderSession             = "Session"
	HeaderServer              = "Server"
	HeaderSpeed               = "Speed"
	HeaderTransport           = "Transport"
	HeaderUnsupported         = "Unsupported"
	HeaderUserAgent           = "User-Agent"
	HeaderVary                = "Vary"
)

// Content Types
const (
	ContentTypeSDP = "application/sdp"
)

// RTSP Versions
const (
	RTSPVersion1_0 = "RTSP/1.0"
)