// SPDX-License-Identifier: BUSL-1.1

#include "settings_darwin.h"

#include <stdlib.h>

#include <CoreFoundation/CoreFoundation.h>
#include <SystemConfiguration/SystemConfiguration.h>

static void append_string(CFMutableStringRef out, CFStringRef name, CFTypeRef value)
{
    if (value != NULL && CFGetTypeID(value) == CFStringGetTypeID()) {
        CFStringAppendFormat(out, NULL, CFSTR("%@\t%@\n"), name, value);
    }
}

static void append_strings(CFMutableStringRef out, CFStringRef name, CFTypeRef values)
{
    if (values == NULL || CFGetTypeID(values) != CFArrayGetTypeID()) {
        return;
    }
    for (CFIndex i = 0; i < CFArrayGetCount(values); i++) {
        append_string(out, name, CFArrayGetValueAtIndex(values, i));
    }
}

static void append_ipv4(CFMutableStringRef out, SCNetworkServiceRef service)
{
    SCNetworkProtocolRef protocol = SCNetworkServiceCopyProtocol(service, kSCNetworkProtocolTypeIPv4);
    CFDictionaryRef      settings =
        protocol == NULL ? NULL : SCNetworkProtocolGetConfiguration(protocol);
    if (settings == NULL || !SCNetworkProtocolGetEnabled(protocol)) {
        append_string(out, CFSTR("method"), CFSTR("Off"));
    } else {
        append_string(out, CFSTR("method"),
                      CFDictionaryGetValue(settings, kSCPropNetIPv4ConfigMethod));
        append_string(out, CFSTR("client"),
                      CFDictionaryGetValue(settings, kSCPropNetIPv4DHCPClientID));
        append_strings(out, CFSTR("address"),
                       CFDictionaryGetValue(settings, kSCPropNetIPv4Addresses));
        append_strings(out, CFSTR("mask"),
                       CFDictionaryGetValue(settings, kSCPropNetIPv4SubnetMasks));
        append_string(out, CFSTR("router"), CFDictionaryGetValue(settings, kSCPropNetIPv4Router));
    }
    if (protocol != NULL) {
        CFRelease(protocol);
    }
}

static void append_dns(CFMutableStringRef out, SCNetworkServiceRef service)
{
    SCNetworkProtocolRef protocol = SCNetworkServiceCopyProtocol(service, kSCNetworkProtocolTypeDNS);
    if (protocol == NULL) {
        return;
    }
    CFDictionaryRef settings = SCNetworkProtocolGetConfiguration(protocol);
    if (settings != NULL) {
        append_strings(out, CFSTR("dns"),
                       CFDictionaryGetValue(settings, kSCPropNetDNSServerAddresses));
    }
    CFRelease(protocol);
}

static bool is_service(SCNetworkServiceRef service, CFStringRef ifname, CFStringRef wanted)
{
    SCNetworkInterfaceRef interface = SCNetworkServiceGetInterface(service);
    CFStringRef           bsd = interface == NULL ? NULL : SCNetworkInterfaceGetBSDName(interface);
    CFStringRef           name = SCNetworkServiceGetName(service);
    return bsd != NULL && name != NULL && CFEqual(bsd, ifname) && CFEqual(name, wanted);
}

static char *copy_utf8(CFStringRef str)
{
    CFIndex size =
        CFStringGetMaximumSizeForEncoding(CFStringGetLength(str), kCFStringEncodingUTF8) + 1;
    char *result = malloc((size_t)size);
    if (result != NULL && !CFStringGetCString(str, result, size, kCFStringEncodingUTF8)) {
        free(result);
        return NULL;
    }
    return result;
}

static char *read_service(SCPreferencesRef prefs, CFStringRef ifname, CFStringRef wanted)
{
    SCNetworkSetRef set = SCNetworkSetCopyCurrent(prefs);
    if (set == NULL) {
        return NULL;
    }
    CFArrayRef services = SCNetworkSetCopyServices(set);
    CFRelease(set);
    if (services == NULL) {
        return NULL;
    }
    char *result = NULL;
    for (CFIndex i = 0; i < CFArrayGetCount(services) && result == NULL; i++) {
        SCNetworkServiceRef service = CFArrayGetValueAtIndex(services, i);
        if (is_service(service, ifname, wanted)) {
            CFMutableStringRef out = CFStringCreateMutable(NULL, 0);
            append_ipv4(out, service);
            append_dns(out, service);
            result = copy_utf8(out);
            CFRelease(out);
        }
    }
    CFRelease(services);
    return result;
}

char *ipv4_settings(const char *ifname, const char *service)
{
    SCPreferencesRef prefs  = SCPreferencesCreate(NULL, CFSTR("seed"), NULL);
    CFStringRef      bsd    = CFStringCreateWithCString(NULL, ifname, kCFStringEncodingUTF8);
    CFStringRef      wanted = CFStringCreateWithCString(NULL, service, kCFStringEncodingUTF8);
    char            *result = NULL;
    if (prefs != NULL && bsd != NULL && wanted != NULL) {
        result = read_service(prefs, bsd, wanted);
    }
    if (wanted != NULL) {
        CFRelease(wanted);
    }
    if (bsd != NULL) {
        CFRelease(bsd);
    }
    if (prefs != NULL) {
        CFRelease(prefs);
    }
    return result;
}
