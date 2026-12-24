################################################################################
#
# dcportal
#
################################################################################

DCPORTAL_VERSION = 0.1.0
DCPORTAL_SITE = $(BR2_EXTERNAL_DREAMCATCHER_PATH)/../portal
DCPORTAL_SITE_METHOD = local
DCPORTAL_LICENSE = GPL-2.0+
DCPORTAL_GOMOD = dreamcatcher/portal
DCPORTAL_LDFLAGS = -X main.version=$(DCPORTAL_VERSION)

$(eval $(golang-package))
