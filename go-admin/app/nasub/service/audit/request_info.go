package audit

import "context"

// RequestInfoFrom returns a copy of the originating request's audit fields.
func RequestInfoFrom(ctx context.Context) (RequestInfo, bool) {
	info, ok := ctx.Value(requestInfoKey{}).(RequestInfo)
	return info, ok
}

// AcceptedJobContext copies only the audit snapshot. In particular, a job must
// not retain HTTP credentials, request deadlines or the request's audit state.
func AcceptedJobContext(ctx context.Context, status int) context.Context {
	background := context.Background()
	info, ok := RequestInfoFrom(ctx)
	if !ok {
		return background
	}
	info.HTTPStatus = status
	return WithRequestInfo(background, info)
}
